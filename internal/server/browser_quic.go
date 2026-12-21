package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/browser"
	"medodpi/internal/experiment"
	"medodpi/internal/vpn"
)

// browserUDPRelay owns one exact loopback browser peer and one upstream socket.
// It never intercepts other applications or changes system routes.
type browserUDPRelay struct {
	local         *net.UDPConn
	upstream      net.Conn
	mu            sync.Mutex
	peer          *net.UDPAddr
	plan          *experiment.BrowserQUICPlan
	err           error
	lastRejected  error
	firstRejected error
	done          chan struct{}
}

func newBrowserUDPRelay(ctx context.Context, upstream net.Conn, c experiment.Config, onPlan func(*browserUDPRelay, experiment.BrowserQUICPlan) error) (*browserUDPRelay, error) {
	local, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	r := &browserUDPRelay{local: local, upstream: upstream, done: make(chan struct{})}
	shutdown := func() { _ = local.Close(); _ = upstream.Close() }
	stop := context.AfterFunc(ctx, shutdown)
	var workers sync.WaitGroup
	workers.Add(2)
	setError := func(e error) {
		r.mu.Lock()
		if ctx.Err() == nil && r.err == nil {
			r.err = e
		}
		r.mu.Unlock()
	}
	go func() {
		defer workers.Done()
		defer shutdown()
		buf := make([]byte, 65535)
		first := true
		for {
			n, peer, e := local.ReadFromUDP(buf)
			if e != nil {
				if !errors.Is(e, net.ErrClosed) {
					setError(e)
				}
				return
			}
			r.mu.Lock()
			owned := r.peer == nil || r.peer.String() == peer.String()
			r.mu.Unlock()
			if !owned {
				continue
			}
			wire := append([]byte(nil), buf[:n]...)
			if first {
				plan, e := experiment.CalculateBrowserQUIC(c, wire)
				if e != nil {
					r.mu.Lock()
					if r.firstRejected == nil && len(wire) >= 1200 {
						r.firstRejected = e
					}
					r.lastRejected = e
					r.mu.Unlock()
					continue
				}
				if e = experiment.ValidateBrowserQUIC(c, plan); e != nil {
					setError(e)
					return
				}
				r.mu.Lock()
				r.peer = peer
				r.mu.Unlock()
				if onPlan != nil {
					if e = onPlan(r, plan); e != nil {
						setError(e)
						return
					}
				}
				wire = plan.Candidate
				first = false
				if n, e = upstream.Write(wire); e == nil && n != len(wire) {
					e = io.ErrShortWrite
				}
				if e != nil {
					setError(e)
					return
				}
				r.mu.Lock()
				r.plan = &plan
				r.mu.Unlock()
				continue
			}
			if _, e = upstream.Write(wire); e != nil {
				setError(e)
				return
			}
		}
	}()
	go func() {
		defer workers.Done()
		defer shutdown()
		buf := make([]byte, 65535)
		for {
			n, e := upstream.Read(buf)
			if e != nil {
				if !errors.Is(e, net.ErrClosed) {
					setError(e)
				}
				return
			}
			r.mu.Lock()
			peer := r.peer
			r.mu.Unlock()
			if peer != nil {
				if _, e = local.WriteToUDP(buf[:n], peer); e != nil {
					setError(e)
					return
				}
			}
		}
	}()
	go func() { workers.Wait(); stop(); close(r.done) }()
	return r, nil
}
func (r *browserUDPRelay) Close() { r.local.Close(); r.upstream.Close(); <-r.done }

func (b *browserRun) runQUIC(ctx context.Context) error {
	if err := browserIPv4Policy(b.c); err != nil {
		return err
	}
	target, err := url.Parse(b.c.Browser.URL)
	if err != nil {
		return err
	}
	if b.c.Browser.Browser == "manual" {
		return fmt.Errorf("dedicated Chromium launch is required for QUIC relay ownership")
	}
	ips, err := lookupBrowserIPv4WithOptions(ctx, target.Hostname(), b.c.Browser.DOHURL, browserOutboundInterface(b.c.Browser))
	if err != nil {
		return err
	}
	addresses := browserIPv4Addresses(ips, false)
	if len(addresses) == 0 {
		return fmt.Errorf("target has no usable IPv4 address for the QUIC relay")
	}
	targetPort := target.Port()
	if targetPort == "" {
		targetPort = "443"
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var checkRoute func(string) error
	if b.c.Browser.Mode == "VPN_TUN" {
		checkRoute = func(destination string) error {
			route, err := vpn.LookupDestinationRoute(destination)
			if err != nil || route.Interface != b.c.Browser.Interface {
				return fmt.Errorf("QUIC destination route does not use the selected VPN tunnel")
			}
			return nil
		}
	}
	if bindIface := browserOutboundInterface(b.c.Browser); bindIface != "" {
		if err = bindBrowserInterface(dialer, bindIface); err != nil {
			return err
		}
	}
	addressesWithPort := make([]string, 0, len(addresses))
	for _, address := range addresses {
		addressesWithPort = append(addressesWithPort, net.JoinHostPort(address, targetPort))
	}
	upstream, err := dialBrowserIPv4(ctx, experiment.BrowserQUICNetwork(b.c), addressesWithPort, dialer.DialContext, checkRoute)
	if err != nil {
		return err
	}
	defer upstream.Close()
	remoteHost, _, err := net.SplitHostPort(upstream.RemoteAddr().String())
	if err != nil || net.ParseIP(remoteHost).To4() == nil {
		return fmt.Errorf("QUIC socket did not connect to its pinned IPv4 destination")
	}
	b.directIP = net.ParseIP(remoteHost).To4().String()
	if b.c.Browser.Mode == "VPN_TUN" {
		route, routeErr := vpn.LookupDestinationRoute(b.directIP)
		if routeErr != nil || route.Interface != b.c.Browser.Interface {
			return fmt.Errorf("QUIC destination route no longer uses the selected VPN tunnel")
		}
		b.path.Route = route
	}
	b.path.DNS = "Local IPv4 resolver pinned the selected UDP relay destination to " + b.directIP
	b.path.TrafficLayer = "BROWSER_QUIC_UDP_BEFORE_VPN_ENCRYPTION"
	b.phase = "original"
	var relay *browserUDPRelay
	relay, err = newBrowserUDPRelay(ctx, upstream, b.c, func(relay *browserUDPRelay, p experiment.BrowserQUICPlan) error {
		b.mu.Lock()
		b.captureTransition = true
		b.mu.Unlock()
		defer func() { b.mu.Lock(); b.captureTransition = false; b.mu.Unlock() }()
		if err := b.stopCapture(ctx); err != nil {
			return err
		}
		b.stage(0, "COMPLETED", "Captured the browser's actual QUIC Initial at the owned loopback UDP relay")
		b.stage(1, "RUNNING", "Matching the actual browser UDP datagram against input capture")
		if !b.capturedUDPBytes(p.Original, relay.peer.String(), relay.local.LocalAddr().String(), false) {
			return fmt.Errorf("browser Initial was not present in the original UDP capture")
		}
		b.stage(1, "COMPLETED", "Exact browser Initial bytes matched input capture")
		b.stage(2, "COMPLETED", "Calculated selected frame/header operation from this actual browser Initial")
		b.stage(3, "COMPLETED", "Validated candidate Initial identity, bounds and method parameters")
		b.phase = "result"
		if err := b.startCapture(ctx); err != nil {
			return err
		}
		b.stage(4, "RUNNING", "Submitting candidate through the owned UDP socket on the selected route")
		return nil
	})
	if err != nil {
		return err
	}
	defer relay.Close()
	relayPort := targetPortOf(relay.local.LocalAddr().String())
	b.filter = "udp and (port " + relayPort + " or (host " + b.directIP + " and port " + targetPort + "))"
	b.path.LocalProxy = relay.local.LocalAddr().String()
	b.stage(0, "RUNNING", "Starting capture before dedicated Chromium generates its QUIC connection")
	if err = b.startCapture(ctx); err != nil {
		return err
	}
	b.r.Live.Interface = browserCaptureInterface(b.c.Browser)
	b.r.Live.Filter = b.filter
	b.r.Live.Target = browser.RedactURL(b.c.Browser.URL)
	b.r.Live.NetworkMode = b.c.Browser.Mode
	q := target.Query()
	q.Set("__medodpi_run", b.r.ID)
	target.RawQuery = q.Encode()
	result, browserErr := browser.Run(ctx, browser.LaunchConfig{ID: b.c.Browser.Browser, SessionID: b.path.BrowserSession, URL: target.String(), QUICRelay: relay.local.LocalAddr().String(), Headless: b.c.Browser.Headless, CertificateSPKI: b.c.Browser.CertificateSPKI, OnEvent: func(e browser.Event) {
		b.mu.Lock()
		if len(b.telemetry.Events) < 4096 {
			b.telemetry.Events = append(b.telemetry.Events, e)
		}
		b.publishLocked()
		b.mu.Unlock()
	}})
	relay.Close()
	relay.mu.Lock()
	plan, relayErr := relay.plan, relay.err
	relay.mu.Unlock()
	b.mu.Lock()
	b.telemetry = result
	b.publishLocked()
	b.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if relayErr != nil {
		return relayErr
	}
	if plan == nil {
		if browserErr != nil {
			return browserErr
		}
		return fmt.Errorf("browser supplied no eligible QUIC Initial to the owned relay")
	}
	b.mu.Lock()
	b.path.MethodInputSHA256 = plan.OriginalSHA256
	b.path.UpstreamConnected = true
	b.path.Connections = append(b.path.Connections, browserConnection{Target: net.JoinHostPort(target.Hostname(), targetPort), Browser: relay.peer.String(), Processing: relay.local.LocalAddr().String(), OutboundLocal: upstream.LocalAddr().String(), OutboundRemote: upstream.RemoteAddr().String(), InputSHA256: plan.OriginalSHA256, CandidateSHA256: plan.CandidateSHA256, BytesWritten: len(plan.Candidate)})
	b.r.Live.Plans = append(b.r.Live.Plans, experiment.LiveMethodPlan{MethodID: b.c.Method, MethodName: b.r.Name, Variant: b.c.Variant, Protocol: "QUIC/UDP", ExecutionLocation: "owned dedicated-browser UDP relay before VPN encryption", Operation: "actual browser Initial mutation", Parameters: map[string]any{"QUICPlan": *plan}, Validated: true, EvidenceBoundary: plan.Detail})
	b.r.Live.Outcome.Executed = "METHOD_EXECUTED"
	if browserErr != nil {
		b.r.Live.Errors = append(b.r.Live.Errors, "Browser: "+browserErr.Error())
	}
	b.mu.Unlock()
	b.stage(4, "COMPLETED", "Candidate datagram submitted through the selected owned UDP socket")
	b.stage(5, "RUNNING", "Capturing QUIC response and browser telemetry")
	if err = b.stopCapture(ctx); err != nil {
		return err
	}
	b.stage(5, "COMPLETED", "Actual result UDP capture retained")
	b.stage(6, "RUNNING", "Checking exact candidate datagram on the recorded upstream tuple")
	matched := b.capturedUDPBytes(plan.Candidate, upstream.LocalAddr().String(), upstream.RemoteAddr().String(), false)
	b.mu.Lock()
	b.path.MethodBytesCaptured = matched
	b.path.VerifiedAt = time.Now().UTC()
	b.path.Connections[0].CandidateCaptured = matched
	if matched {
		b.r.Live.Outcome.Transmitted = "PACKET_TRANSMISSION_VERIFIED_AT_CLIENT"
		b.r.Live.Outcome.Validated = "METHOD_OPERATION_OBSERVED"
	}
	assessBrowserEgress(&b.path, matched)
	pageLoaded := result.MainDocumentLoaded && result.PageLoadCompleted && result.MainDocumentStatus >= 200 && result.MainDocumentStatus < 400
	loaded := pageLoaded && result.MainDocumentProtocol == "h3" && result.MainDocumentRemoteIPAddress == "127.0.0.1" && fmt.Sprint(result.MainDocumentRemotePort) == relayPort && matched
	b.r.Assessment = experiment.Assessment{Outcome: "PAGE_NOT_LOADED_AFTER_METHOD; FILTERING_CAUSE_UNCONFIRMED", Level: "CLIENT_CAPTURE_AND_BROWSER_TELEMETRY", ApplicationSucceeded: loaded, Detail: "Actual QUIC Initial mutation and page telemetry are measured separately. Diagnostic variants can deliberately fail protocol validation. Later retransmissions pass unchanged."}
	if loaded {
		b.r.Assessment.Outcome = "PAGE_LOADED_AFTER_METHOD; DPI_CAUSATION_UNVERIFIED"
	} else if pageLoaded {
		b.r.Assessment.Outcome = "PAGE_LOADED_WITH_QUIC_PATH_UNCONFIRMED"
	}
	b.r.Live.Outcome.Detail = b.r.Assessment.Detail
	b.mu.Unlock()
	if !matched {
		return fmt.Errorf("candidate QUIC datagram was not captured on the recorded upstream socket")
	}
	b.stage(6, "COMPLETED", "Exact candidate observed on the selected upstream UDP tuple")
	b.stage(7, "RUNNING", "Saving the correlated browser/QUIC/capture report")
	if err = b.persistResult(ctx); err != nil {
		return err
	}
	b.stage(7, "COMPLETED", "Browser QUIC report saved")
	return nil
}

func targetPortOf(address string) string { _, port, _ := net.SplitHostPort(address); return port }
func relayAddress(c net.Conn, remote bool) string {
	if remote {
		return c.RemoteAddr().String()
	}
	return c.LocalAddr().String()
}
func (b *browserRun) capturedUDPBytes(needle []byte, client, server string, input bool) bool {
	for offset := 0; ; offset += 2000 {
		rows, count, err := b.s.Capture.Packets("udp", 0, offset, 2000)
		if err != nil {
			return false
		}
		for _, row := range rows {
			if row.Truncated {
				continue
			}
			if !input && (row.Source != targetHost(client) || row.Destination != targetHost(server)) {
				continue
			}
			// Capture payload is decoded from its actual link layer, including loopback.
			if browserUDPPacketMatches(row.Raw, row.LinkType, needle, client, server, input) {
				return true
			}
		}
		if offset+len(rows) >= count || len(rows) == 0 {
			return false
		}
	}
}

func browserUDPPacketMatches(raw []byte, link int, needle []byte, client, server string, input bool) bool {
	decoded := gopacket.NewPacket(raw, layers.LinkType(link), gopacket.Default)
	udp, ok := decoded.Layer(layers.LayerTypeUDP).(*layers.UDP)
	if !ok || decoded.NetworkLayer() == nil {
		return false
	}
	if !bytes.Equal(udp.Payload, needle) {
		return false
	}
	if input {
		return true
	}
	src := net.JoinHostPort(decoded.NetworkLayer().NetworkFlow().Src().String(), strconv.Itoa(int(udp.SrcPort)))
	dst := net.JoinHostPort(decoded.NetworkLayer().NetworkFlow().Dst().String(), strconv.Itoa(int(udp.DstPort)))
	return src == client && dst == server
}
