package server

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/vpn"
)

// Keep bytes read ahead while parsing the CONNECT response in the tunnel stream.
type bufferedTunnelConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedTunnelConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

func (c *bufferedTunnelConn) CloseWrite() error {
	if conn, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return conn.CloseWrite()
	}
	return nil
}

func (b *browserRun) upstreamContext() context.Context {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.upstreamCtx == nil {
		b.upstreamCtx, b.stopUpstream = context.WithCancel(b.ctx)
	}
	return b.upstreamCtx
}

func (b *browserRun) cancelTunnels() {
	b.mu.Lock()
	b.stopping = true
	b.processingOnce.Do(func() {
		if b.processingReady != nil {
			close(b.processingReady)
		}
	})
	stopUpstream, tunnels := b.stopUpstream, b.tunnels
	b.tunnels = nil
	b.mu.Unlock()
	// Socket close can wait for in-flight IO. Do not hold the progress lock:
	// handlers need it to finish and status must remain available during STOP.
	if stopUpstream != nil {
		stopUpstream()
	}
	for _, conn := range tunnels {
		_ = conn.Close()
	}
}

func (b *browserRun) ownTunnel(conn net.Conn) bool {
	b.mu.Lock()
	if b.stopping {
		b.mu.Unlock()
		_ = conn.Close()
		return false
	}
	b.tunnels = append(b.tunnels, conn)
	b.mu.Unlock()
	return true
}

func (b *browserRun) releaseTunnel(conn net.Conn) {
	b.mu.Lock()
	for i, owned := range b.tunnels {
		if owned == conn {
			last := len(b.tunnels) - 1
			b.tunnels[i], b.tunnels[last] = b.tunnels[last], nil
			b.tunnels = b.tunnels[:last]
			break
		}
	}
	b.mu.Unlock()
	_ = conn.Close()
}

func (b *browserRun) dialUpstream(target string) (net.Conn, error) {
	if !validBrowserCONNECTAuthority(target) {
		return nil, fmt.Errorf("invalid CONNECT destination")
	}
	main, _ := url.Parse(b.c.Browser.URL)
	host, port, _ := net.SplitHostPort(target)
	mainPort := main.Port()
	if mainPort == "" {
		mainPort = browserDefaultPort(main.Scheme)
	}
	isMain := main.Hostname() != "" && strings.EqualFold(host, main.Hostname()) && port == mainPort
	if browserExactTarget(b.c.Method) && !isMain {
		return nil, fmt.Errorf("this test is restricted to the selected test hostname and port")
	}
	if !isMain {
		if port != "443" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
			return nil, fmt.Errorf("additional browser destinations require public HTTPS on port 443")
		}
		if ip := net.ParseIP(host); ip != nil && (!ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
			return nil, fmt.Errorf("additional browser destinations must be public addresses")
		}
	}
	if b.s != nil && strings.EqualFold(target, b.s.Host) {
		return nil, fmt.Errorf("the MedoDPI control connection cannot be proxied")
	}
	if err := browserIPv4Policy(b.c); err != nil {
		return nil, err
	}
	// Negotiation sockets are not yet owned tunnels. Give every pending dial
	// and proxy handshake a context that STOP cancels before waiting for workers.
	b.mu.Lock()
	if b.stopping {
		b.mu.Unlock()
		return nil, context.Canceled
	}
	if b.upstreamCtx == nil {
		b.upstreamCtx, b.stopUpstream = context.WithCancel(b.ctx)
	}
	ctx := b.upstreamCtx
	b.mu.Unlock()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if bindIface := browserOutboundInterface(b.c.Browser); bindIface != "" {
		allowLoopbackReceive := experiment.BrowserTCPReceiverUsesLoopbackInjection(b.c.Method, b.c.Variant)
		if err := bindBrowserInterfaceWithOptions(dialer, bindIface, allowLoopbackReceive); err != nil {
			return nil, err
		}
	}
	addresses, err := b.upstreamIPv4Addresses(ctx, host, port, isMain)
	if err != nil {
		return nil, err
	}
	if b.c.Browser.Mode == "DIRECT" || b.c.Browser.Mode == "VPN_TUN" {
		network := "tcp4"
		if b.tcpInterceptor != nil {
			b.tcpInterceptor.ConfigureDialer(dialer)
			network = b.tcpInterceptor.Network()
		}
		var checkRoute func(string) error
		if b.c.Browser.Mode == "VPN_TUN" {
			checkRoute = func(destination string) error {
				route, err := vpn.LookupDestinationRoute(destination)
				if err != nil || route.Interface != b.c.Browser.Interface {
					return fmt.Errorf("browser destination no longer uses the selected VPN tunnel")
				}
				return nil
			}
		}
		return dialBrowserIPv4(ctx, network, addresses, dialer.DialContext, checkRoute)
	}
	u, err := url.Parse(b.c.Browser.Proxy)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "socks5" {
		d, e := proxy.SOCKS5("tcp4", u.Host, nil, dialer)
		if e != nil {
			return nil, e
		}
		cd, ok := d.(proxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("selected SOCKS adapter lacks cancellation")
		}
		return dialBrowserIPv4(ctx, "tcp4", addresses, func(ctx context.Context, _ string, address string) (net.Conn, error) {
			return cd.DialContext(ctx, "tcp4", address)
		}, nil)
	}
	return dialBrowserIPv4(ctx, "tcp4", addresses, func(ctx context.Context, _ string, address string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, "tcp4", u.Host)
		if err != nil {
			return nil, err
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		stop := contextClose(ctx, conn)
		failed := true
		defer func() {
			stop()
			if failed {
				_ = conn.Close()
			}
		}()
		if _, err = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", address, address); err != nil {
			return nil, err
		}
		reader := bufio.NewReader(conn)
		response, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("selected upstream proxy rejected CONNECT (status %d)", response.StatusCode)
		}
		_ = conn.SetDeadline(time.Time{})
		failed = false
		return &bufferedTunnelConn{Conn: conn, reader: reader}, nil
	}, nil)
}

func browserOutboundInterface(cfg *experiment.BrowserConfig) string {
	if cfg == nil {
		return ""
	}
	if cfg.Mode == "VPN_TUN" && cfg.Interface != "" && cfg.Interface != "any" && cfg.Interface != "lo" {
		return cfg.Interface
	}
	if cfg.Mode == "DIRECT" && cfg.OutboundInterface != "" && cfg.OutboundInterface != "any" && cfg.OutboundInterface != "lo" {
		return cfg.OutboundInterface
	}
	return ""
}

func (b *browserRun) upstreamIPv4Addresses(ctx context.Context, host, port string, isMain bool) ([]string, error) {
	if isMain && b.directIP != "" {
		if net.ParseIP(b.directIP).To4() == nil {
			return nil, fmt.Errorf("live browser target is not pinned to IPv4")
		}
		return []string{net.JoinHostPort(b.directIP, port)}, nil
	}
	var dohURL, outIface string
	if b.c.Browser != nil {
		dohURL = b.c.Browser.DOHURL
		outIface = browserOutboundInterface(b.c.Browser)
	}
	return publicBrowserAddressesWithOptions(ctx, host, port, dohURL, outIface)
}

func validBrowserCONNECTAuthority(authority string) bool {
	u, err := url.Parse("https://" + authority)
	if err != nil || u.Host != authority || u.User != nil {
		return false
	}
	host, port, err := net.SplitHostPort(authority)
	if err != nil || host == "" {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535 && strings.IndexFunc(port, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

func (b *browserRun) observeBrowserFlow(ctx context.Context, client, server string) (*flow.Flow, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	for {
		for _, f := range b.s.Capture.Flows() {
			if f.Client == "["+targetHost(client)+"]:"+targetPort(client) && f.Server == "["+targetHost(server)+"]:"+targetPort(server) && f.Handshake && f.State == "ESTABLISHED" {
				return f.Snapshot(), nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout.C:
			return nil, fmt.Errorf("upstream TCP handshake was not captured; no candidate packet sent")
		case <-ticker.C:
		}
	}
}

func (b *browserRun) executeBrowserRawMethod(original []byte, upstream net.Conn) error {
	if b.c.Method < 1 || b.c.Method > 5 {
		return nil
	}
	decoy, err := experiment.ReplaceBrowserClientHelloSNI(original, b.c.Browser.DecoySNI)
	if err != nil {
		return err
	}
	// Keep the single raw TCP decoy segment within a standard 1500-byte IPv4 MTU
	// (20B IP + up to 60B TCP options -> <= 1400B payload) so modern ~1893-byte
	// Firefox post-quantum ClientHellos do not hit EMSGSIZE or IP fragmentation.
	client, server := upstream.LocalAddr().String(), upstream.RemoteAddr().String()
	rawIface := b.c.Browser.Interface
	if outIface := browserOutboundInterface(b.c.Browser); outIface != "" {
		rawIface = outIface
	}
	mtuIface := rawIface
	if mtuIface == "" || mtuIface == "any" {
		if route, routeErr := vpn.LookupDestinationRoute(targetHost(server)); routeErr == nil && route.Interface != "" {
			mtuIface = route.Interface
		}
	}
	maxPayload := 1400
	if mtuIface != "" && mtuIface != "any" {
		if dev, devErr := net.InterfaceByName(mtuIface); devErr == nil && dev.MTU >= 576 {
			if limit := dev.MTU - 80; limit < maxPayload {
				maxPayload = limit
			}
		}
	}
	if maxPayload < 512 {
		maxPayload = 512
	}
	decoySegment := experiment.BrowserRawDecoySegment(decoy, maxPayload)
	upstreamCtx := b.upstreamContext()
	state, err := b.observeBrowserFlow(upstreamCtx, client, server)
	if err != nil {
		return err
	}
	candidate := b.c
	candidate.Payload = string(decoySegment)
	plan, err := experiment.BuildBrowserRawTCPPlan(candidate, state, client, server)
	if err != nil {
		return err
	}
	if err = experiment.ValidateRawTCPPlan(plan, time.Now()); err != nil {
		return err
	}
	sent, err := experiment.TransmitBrowserRawTCP(upstreamCtx, plan, rawIface)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.methodPlans = append(b.methodPlans, plan)
	b.r.Live.Outcome.Executed = "METHOD_EXECUTED"
	b.r.Live.Outcome.Transmitted = "RAW_PACKET_SEND_SUCCEEDED"
	b.r.Live.Outcome.ProtocolDesynchronization = "NOT_MEASURED"
	b.r.Live.Outcome.Detail = fmt.Sprintf("Submitted %d packet(s); capture and browser page result are reported separately", sent)
	b.r.Live.Plans = append(b.r.Live.Plans, experiment.LiveMethodPlan{MethodID: b.c.Method, MethodName: b.r.Name, Variant: b.c.Variant, Protocol: "TCP", ExecutionLocation: "authorized browser HTTPS connection", Operation: "single raw TCP insertion before the real ClientHello", Parameters: map[string]any{"RawTCPPlan": plan, "DecoySNI": b.c.Browser.DecoySNI}, Validated: true, EvidenceBoundary: "Client transmission does not establish middlebox receipt or desynchronization."})
	b.publishLocked()
	b.mu.Unlock()
	_ = sent
	return nil
}

func (b *browserRun) calculateTLS(original []byte) (experiment.BrowserTLSPlan, []experiment.ChainObservation, error) {
	if len(b.c.Chain) == 0 {
		p, err := experiment.CalculateBrowserTLS(b.c, original)
		if err == nil {
			err = experiment.ValidateBrowserTLS(b.c, p)
		}
		p.Validated = err == nil
		return p, nil, err
	}
	wire, steps, err := experiment.ComposeTLSChain(b.c.Chain, original)
	if err == nil {
		err = experiment.ValidateTLSChain(b.c.Chain, original, wire)
	}
	p := experiment.BrowserTLSPlan{Method: b.c.Method, Variant: b.c.Variant, Original: original, Candidate: wire, OriginalSHA256: experiment.BrowserInputHash(original), CandidateSHA256: experiment.BrowserInputHash(wire), Validated: err == nil}
	if len(steps) > 0 {
		p.RecordLengths = steps[len(steps)-1].RecordLengths
	}
	return p, steps, err
}

func (b *browserRun) connectionError(err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if errors.Is(err, net.ErrClosed) && (b.stopping || (b.ctx != nil && b.ctx.Err() != nil)) {
		return
	}
	if len(b.r.Live.Errors) < 128 && !slices.Contains(b.r.Live.Errors, err.Error()) {
		b.r.Live.Errors = append(b.r.Live.Errors, err.Error())
	}
	b.publishLocked()
}

func (b *browserRun) relayHijacked(conn net.Conn, buffered *bufio.ReadWriter, target string, prefix []byte) {
	select {
	case <-b.ctx.Done():
		return
	case <-b.processingReady:
	}
	b.mu.Lock()
	stopped := b.stopping || !b.processingOK
	b.mu.Unlock()
	if stopped {
		return
	}
	if len(prefix) == 0 {
		b.connectionError(fmt.Errorf("additional connection has no complete ClientHello"))
		return
	}
	var plan experiment.BrowserTLSPlan
	var steps []experiment.ChainObservation
	var err error
	inputHash := experiment.BrowserInputHash(prefix)
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) {
		plan, steps, err = b.calculateTLS(prefix)
		if err != nil {
			b.connectionError(err)
			return
		}
	}
	upstream, err := b.dialUpstream(target)
	if err != nil {
		b.connectionError(err)
		return
	}
	if !b.ownTunnel(upstream) {
		return
	}
	defer b.releaseTunnel(upstream)
	closeOnStop := contextClose(b.ctx, upstream)
	defer closeOnStop()
	_ = upstream.SetDeadline(time.Now().Add(20 * time.Second))
	if b.c.Method >= 1 && b.c.Method <= 5 {
		if err := b.executeBrowserRawMethod(prefix, upstream); err != nil {
			b.connectionError(err)
			return
		}
	} else if !experiment.BrowserTCPMethod(b.c.Method) {
		prefix = plan.Candidate
	}
	var writeErr error
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) && len(plan.RecordLengths) > 1 {
		writeErr = writeBrowserTLSRecords(upstream, prefix, plan.RecordLengths)
	} else {
		writeErr = writeBrowserBytes(upstream, prefix)
	}
	if writeErr != nil {
		err := writeErr
		b.connectionError(err)
		return
	}
	if b.c.Browser.Browser == "manual" {
		_ = conn.SetDeadline(time.Time{})
		_ = upstream.SetDeadline(time.Time{})
	}
	b.mu.Lock()
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) {
		b.plans = append(b.plans, plan)
	}
	b.path.Connections = append(b.path.Connections, browserConnection{Target: target, Browser: conn.RemoteAddr().String(), Processing: conn.LocalAddr().String(), OutboundLocal: upstream.LocalAddr().String(), OutboundRemote: upstream.RemoteAddr().String(), InputSHA256: inputHash, CandidateSHA256: experiment.BrowserInputHash(prefix), BytesWritten: len(prefix), ChainSteps: steps})
	b.publishLocked()
	b.mu.Unlock()
	copyDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, buffered)
		if tcp, ok := upstream.(interface{ CloseWrite() error }); ok {
			_ = tcp.CloseWrite()
		}
		close(copyDone)
	}()
	_, _ = io.Copy(conn, upstream)
	_ = conn.Close()
	_ = upstream.Close()
	<-copyDone
}

func writeBrowserBytes(conn net.Conn, data []byte) error {
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

// writeBrowserTLSRecords disables Nagle and writes each fragmented TLS record
// individually so the kernel emits separate TCP segments on the wire instead of
// coalescing all split ClientHello records back into one TCP payload.
func writeBrowserTLSRecords(conn net.Conn, data []byte, recordLengths []int) error {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	if len(recordLengths) <= 1 {
		return writeBrowserBytes(conn, data)
	}
	offset := 0
	for idx, payloadLen := range recordLengths {
		chunkLen := 5 + payloadLen
		if offset+chunkLen > len(data) {
			return writeBrowserBytes(conn, data[offset:])
		}
		if err := writeBrowserBytes(conn, data[offset:offset+chunkLen]); err != nil {
			return err
		}
		offset += chunkLen
		// Brief pacing between the first few split records prevents the Linux
		// TCP stack from coalescing tiny adjacent writes before transmission.
		if idx < 8 && offset < len(data) {
			time.Sleep(2 * time.Millisecond)
		}
	}
	if offset < len(data) {
		return writeBrowserBytes(conn, data[offset:])
	}
	return nil
}

func (b *browserRun) handleCONNECT(w http.ResponseWriter, r *http.Request) {
	if b.acceptReady != nil {
		select {
		case <-b.acceptReady:
		case <-b.ctx.Done():
			return
		case <-r.Context().Done():
			return
		}
	}
	if experiment.BrowserHTTPMethod(b.c.Method) {
		b.handleBrowserHTTP(w, r)
		return
	}
	target, _ := url.Parse(b.c.Browser.URL)
	port := target.Port()
	if port == "" {
		port = "443"
	}
	authorized := net.JoinHostPort(target.Hostname(), port)
	if r.Method != "CONNECT" {
		http.Error(w, "Outside the authorized experiment endpoint", http.StatusForbidden)
		return
	}
	if !validBrowserCONNECTAuthority(r.Host) {
		http.Error(w, "Invalid CONNECT destination", http.StatusBadRequest)
		return
	}
	// Packet methods authorize one endpoint. Chromium's own background
	// requests must not receive the chosen packet operation or contribute
	// unrelated proof requirements to this experiment's capture.
	if browserExactTarget(b.c.Method) && !strings.EqualFold(r.Host, authorized) {
		http.Error(w, "This test is restricted to the selected test hostname and port", http.StatusForbidden)
		return
	}
	// Register workers under the same lock as STOP. No hijacked connection can
	// appear after cleanup has begun or escape the manager's cancellation scope.
	b.mu.Lock()
	if b.stopping || len(b.tunnels) >= 256 {
		b.mu.Unlock()
		http.Error(w, "Experiment stopped", 503)
		return
	}
	b.workers.Add(1)
	b.mu.Unlock()
	defer b.workers.Done()
	conn, buffered, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	if !b.ownTunnel(conn) {
		return
	}
	defer b.releaseTunnel(conn)
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	closeOnStop := contextClose(b.ctx, conn)
	defer closeOnStop()
	if _, err = buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	if err = buffered.Flush(); err != nil {
		return
	}
	header := make([]byte, 5)
	if _, err = io.ReadFull(buffered, header); err != nil {
		return
	}
	n := int(binary.BigEndian.Uint16(header[3:5]))
	if header[0] != 22 || n < 4 || n > 16384 {
		return
	}
	original := make([]byte, 5+n)
	copy(original, header)
	if _, err = io.ReadFull(buffered, original[5:]); err != nil {
		return
	}
	if (b.c.Browser.Browser != "manual" || b.c.Browser.URL != "") && !strings.EqualFold(r.Host, authorized) {
		b.relayHijacked(conn, buffered, r.Host, original)
		return
	}
	if b.c.Browser.Browser == "manual" && b.c.Browser.URL == "" && isBrowserBackgroundHost(r.Host) {
		b.relayHijacked(conn, buffered, r.Host, original)
		return
	}
	b.mu.Lock()
	alreadyStarted := b.methodStarted
	b.methodStarted = true
	b.mu.Unlock()
	if alreadyStarted {
		b.relayHijacked(conn, buffered, r.Host, original)
		return
	}
	fail := func(err error) {
		if errors.Is(err, context.Canceled) {
			return
		}
		b.connectionError(err)
		if p, ok := b.ctx.Value(manualProxyKey{}).(*manualProxySession); ok {
			p.mu.Lock()
			p.errorText = err.Error()
			p.mu.Unlock()
			p.cancel()
		}
	}
	defer b.processingOnce.Do(func() { close(b.processingReady) })
	b.mu.Lock()
	b.captureTransition = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.captureTransition = false; b.mu.Unlock() }()
	if err = b.stopCapture(b.ctx); err != nil {
		fail(err)
		return
	}
	b.stage(0, "COMPLETED", "Original browser connection and ClientHello retained in the original PCAP")
	b.stage(1, "RUNNING", "Analyzing the browser's actual captured ClientHello and selected proxy path")
	if !b.capturedBytes(original, conn.RemoteAddr().String(), conn.LocalAddr().String()) {
		fail(fmt.Errorf("original browser ClientHello not found in actual captured stream"))
		return
	}
	b.stage(1, "COMPLETED", "Exact browser ClientHello bytes matched the captured input stream")
	b.stage(2, "RUNNING", "Calculating TLS boundaries from this browser ClientHello")
	var tlsPlan experiment.BrowserTLSPlan
	if b.c.Method >= 1 && b.c.Method <= 5 {
		decoy, e := experiment.ReplaceBrowserClientHelloSNI(original, b.c.Browser.DecoySNI)
		if e != nil {
			fail(e)
			return
		}
		b.mu.Lock()
		b.path.MethodInputSHA256 = experiment.BrowserInputHash(original)
		b.publishLocked()
		b.mu.Unlock()
		b.stage(2, "COMPLETED", "Built a same-length decoy ClientHello payload for raw TCP insertion")
		b.stage(3, "RUNNING", "Checking selected method, destination authorization and same-length TLS bytes")
		if len(decoy) != len(original) {
			fail(fmt.Errorf("decoy ClientHello changed TLS record length"))
			return
		}
		b.stage(3, "COMPLETED", "Validated bounded candidate payload; current TCP fields are checked after upstream handshake capture")
	} else if experiment.BrowserTCPMethod(b.c.Method) {
		b.mu.Lock()
		b.path.MethodInputSHA256 = experiment.BrowserInputHash(original)
		b.publishLocked()
		b.mu.Unlock()
		b.stage(2, "COMPLETED", "Retained actual browser bytes; TCP operations use owned socket state")
		b.stage(3, "COMPLETED", "Validated TCP variant and socket interception path")
	} else {
		var chainSteps []experiment.ChainObservation
		tlsPlan, chainSteps, err = b.calculateTLS(original)
		if err != nil {
			fail(err)
			return
		}
		if b.c.Browser.ObservationOnly || b.c.Browser.Baseline {
			b.stage(2, "COMPLETED", "Recorded the original TLS record for unchanged relay")
		} else {
			b.stage(2, "COMPLETED", "Selected method calculated record boundaries from this browser ClientHello")
		}
		b.stage(3, "RUNNING", "Validating method identity, selected TLS operation and authorized endpoint")
		if len(b.c.Chain) > 0 {
			err = experiment.ValidateTLSChain(b.c.Chain, original, tlsPlan.Candidate)
		} else {
			err = experiment.ValidateBrowserTLS(b.c, tlsPlan)
		}
		if err != nil {
			fail(err)
			return
		}
		tlsPlan.Validated = true
		b.mu.Lock()
		b.plans = append(b.plans, tlsPlan)
		b.path.MethodInputSHA256 = tlsPlan.OriginalSHA256
		if len(chainSteps) > 0 {
			b.r.Chain = &experiment.ChainResult{Steps: chainSteps}
		}
		b.publishLocked()
		b.mu.Unlock()
		b.stage(3, "COMPLETED", "Independent validator approved the actual browser input and candidate records")
	}
	b.phase = "result"
	b.stage(4, "RUNNING", "Preparing result capture and the selected upstream path")
	if err = b.startCapture(b.ctx); err != nil {
		fail(err)
		return
	}
	b.mu.Lock()
	b.captureTransition = false
	b.processingOK = true
	b.mu.Unlock()
	b.processingOnce.Do(func() { close(b.processingReady) })
	b.stage(4, "RUNNING", "Opening the selected upstream path; no direct fallback is permitted")
	upstream, err := b.dialUpstream(r.Host)
	if err != nil {
		if b.receiverHandshakeFailed(r.Host, conn.RemoteAddr().String(), conn.LocalAddr().String(), err) {
			return
		}
		fail(err)
		return
	}
	if !b.ownTunnel(upstream) {
		return
	}
	defer b.releaseTunnel(upstream)
	closeUpstream := contextClose(b.ctx, upstream)
	defer closeUpstream()
	_ = upstream.SetDeadline(time.Now().Add(20 * time.Second))
	if b.c.Method >= 1 && b.c.Method <= 5 {
		if err = b.executeBrowserRawMethod(original, upstream); err != nil {
			fail(err)
			return
		}
	}
	outbound := original
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) {
		outbound = tlsPlan.Candidate
	}
	var writeErr error
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) && len(tlsPlan.RecordLengths) > 1 {
		writeErr = writeBrowserTLSRecords(upstream, outbound, tlsPlan.RecordLengths)
	} else {
		writeErr = writeBrowserBytes(upstream, outbound)
	}
	if writeErr != nil {
		fail(writeErr)
		return
	}
	written := len(outbound)
	b.mu.Lock()
	b.r.Live.Outcome.Executed = browserExecutionLabel(b.c.Browser)
	b.path.UpstreamConnected = true
	candidateHash := experiment.BrowserInputHash(outbound)
	if b.c.Method > 5 && !experiment.BrowserTCPMethod(b.c.Method) {
		candidateHash = tlsPlan.CandidateSHA256
	}
	connection := browserConnection{Target: r.Host, Browser: conn.RemoteAddr().String(), Processing: conn.LocalAddr().String(), OutboundLocal: upstream.LocalAddr().String(), OutboundRemote: upstream.RemoteAddr().String(), InputSHA256: experiment.BrowserInputHash(original), CandidateSHA256: candidateHash, BytesWritten: written}
	if b.r.Chain != nil {
		connection.ChainSteps = b.r.Chain.Steps
		b.r.Chain.Client, b.r.Chain.Server = upstream.LocalAddr().String(), upstream.RemoteAddr().String()
	}
	b.path.Connections = append(b.path.Connections, connection)
	b.publishLocked()
	b.mu.Unlock()
	if b.c.Browser.Browser == "manual" {
		_ = conn.SetDeadline(time.Time{})
		_ = upstream.SetDeadline(time.Time{})
	}
	sent := "Authorized browser connection sent with the selected method operation"
	if b.c.Browser.ObservationOnly || b.c.Browser.Baseline {
		sent = "Relayed the original browser TLS record unchanged"
	}
	b.stage(4, "COMPLETED", sent)
	b.stage(5, "RUNNING", "Capturing the browser response path")
	// Preserve buffered bytes after the first record. Forward both directions
	// without decrypting TLS or impersonating the controlled HTTPS server.
	copyDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, buffered)
		if t, ok := upstream.(interface{ CloseWrite() error }); ok {
			_ = t.CloseWrite()
		}
		close(copyDone)
	}()
	_, _ = io.Copy(conn, upstream)
	_ = conn.Close()
	_ = upstream.Close()
	<-copyDone
}
func isBrowserBackgroundHost(authority string) bool {
	host, _, err := net.SplitHostPort(authority)
	if err != nil {
		host = authority
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	switch host {
	case "detectportal.firefox.com", "aus5.mozilla.org", "normandy.cdn.mozilla.net", "snippets.cdn.mozilla.net", "content-signature-2.cdn.mozilla.net":
		return true
	}
	for _, suffix := range []string{".services.mozilla.com", ".services.mozilla.org", ".telemetry.mozilla.org", ".telemetry.mozilla.com"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

