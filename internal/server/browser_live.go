package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"golang.org/x/net/idna"
	"medodpi/internal/browser"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"medodpi/internal/storage"
	"medodpi/internal/vpn"
)

var browserStages = []string{"CAPTURE", "ANALYZE", "CALCULATE", "VALIDATE", "EXECUTE", "CAPTURE RESULTS", "ANALYZE RESULTS", "DISPLAY RESULTS"}

type browserPath struct {
	Mode, Provider, VPNSession, Ownership, UpstreamProxy, DNS, VPNPath, EndpointReceipt string
	ExpectedVPNPeer, ObservedEndpointPeer, EgressEvidence                               string
	BrowserSession, RunID, MethodInputSHA256                                            string
	UpstreamConnected, MethodBytesCaptured                                              bool
	Connections                                                                         []browserConnection
	Route                                                                               any
	VerifiedAt                                                                          time.Time
	LocalProxy, TrafficLayer                                                            string
}
type browserConnection struct {
	Browser, Processing, OutboundLocal, OutboundRemote string
	InputSHA256, CandidateSHA256                       string
	BytesWritten                                       int
	Target                                             string
	ChainSteps                                         []experiment.ChainObservation `json:",omitempty"`
	CandidateCaptured                                  bool
}
type browserRun struct {
	experiment.LiveLifecycle
	s                 *Server
	c                 experiment.Config
	r                 *experiment.Result
	mu                sync.Mutex
	path              browserPath
	telemetry         browser.Result
	plans             []experiment.BrowserTLSPlan
	methodPlans       []experiment.RawTCPPlan
	httpPlans         []experiment.BrowserHTTPPlan
	tcpInterceptor    *experiment.BrowserTCPInterceptor
	captureTransition bool
	active            bool
	phase, filter     string
	directIP          string
	ctx               context.Context
	upstreamCtx       context.Context
	stopUpstream      context.CancelFunc
	workers           sync.WaitGroup
	tunnels           []net.Conn
	stopping          bool
	methodStarted     bool
	processingReady   chan struct{}
	processingOnce    sync.Once
	processingOK      bool
	acceptReady       chan struct{}
}

func (s *Server) browserRoutes() {
	s.manualProxyRoutes()
	s.Mux.HandleFunc("GET /api/v1/live/browser/capabilities", func(w http.ResponseWriter, r *http.Request) { respond(w, browserCapabilities()) })
	s.Mux.HandleFunc("POST /api/v1/live/browser/vpn-method", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Config    experiment.Config
			ProfileID string
			Confirmed bool
		}
		if !body(w, r, &request) {
			return
		}
		c := request.Config
		if c.Browser == nil || c.Browser.Mode != "VPN_TUN" || !request.Confirmed || !c.Confirmed || !c.Browser.Authorized {
			failure(w, 400, fmt.Errorf("confirm the authorized endpoint and VPN connection/test action"))
			return
		}
		if len(liveBrowserMethodRequirements(c)) > 0 {
			failure(w, 400, fmt.Errorf("selected method has no browser adapter"))
			return
		}
		preflight := c
		preflight.Browser = new(experiment.BrowserConfig)
		*preflight.Browser = *c.Browser
		preflight.Browser.Mode = "DIRECT"
		preflight.Browser.Interface = "any"
		if err := validateBrowserRequestContext(r.Context(), preflight); err != nil {
			failure(w, 400, err)
			return
		}
		c.Browser.URL = preflight.Browser.URL
		var connectedSession *vpn.Session
		if request.ProfileID != "" {
			session, connectErr := s.VPN.Connect(request.ProfileID, true)
			if connectErr != nil {
				failure(w, 400, connectErr)
				return
			}
			connectedSession = session
		}
		u, err := url.Parse(c.Browser.URL)
		if err != nil {
			failure(w, 400, fmt.Errorf("invalid browser URL"))
			return
		}
		ips, err := lookupBrowserIPv4WithOptions(r.Context(), u.Hostname(), c.Browser.DOHURL, "")
		if err != nil {
			failure(w, 400, fmt.Errorf("target DNS resolution failed: %w", err))
			return
		}
		destination, selectErr := browserDestinationIP(c, ips)
		if selectErr != nil {
			failure(w, 400, selectErr)
			return
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			route, routeErr := vpn.LookupDestinationRoute(destination)
			if routeErr == nil && route.Interface != "" && route.Interface != "lo" && confirmedTunnel(route.Interface) {
				if request.ProfileID == "" && route.Interface != c.Browser.Interface {
					failure(w, 400, fmt.Errorf("the selected tunnel interface does not carry the destination route"))
					return
				}
				c.Browser.Interface = route.Interface
				c.Browser.Mode = "VPN_TUN"
				if connectedSession != nil {
					c.Browser.VPNSession = connectedSession.ID
				}
				if err = validateBrowserRequestContext(r.Context(), c); err == nil {
					break
				}
			}
			if request.ProfileID == "" {
				failure(w, 400, fmt.Errorf("destination route does not use an active non-loopback VPN interface"))
				return
			}
			if time.Now().After(deadline) {
				failure(w, 503, fmt.Errorf("VPN started but no usable tunnel route to the target appeared within 20 seconds; check provider state and route"))
				return
			}
			select {
			case <-r.Context().Done():
				failure(w, 408, r.Context().Err())
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
		result, err := s.runExperiment(r.Context(), c)
		if err != nil {
			failure(w, 500, err)
			return
		}
		respond(w, result)
	})
	s.Mux.HandleFunc("POST /api/v1/live/browser/multi-method/compatibility", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Methods  []int
			Strategy string
		}
		if !body(w, r, &request) {
			return
		}
		check, err := experiment.CheckBrowserMultiMethodCompatibility(request.Methods, request.Strategy)
		if err != nil {
			failure(w, 400, err)
			return
		}
		respond(w, check)
	})
}

func confirmedTunnel(name string) bool {
	for _, iface := range vpn.Interfaces() {
		if iface.Name == name && iface.ConfirmedTunnel {
			return true
		}
	}
	return false
}

func browserCapabilities() map[string]any {
	launchError := ""
	if runtime.GOOS != "linux" {
		launchError = "Live browser adapters require Linux; offline analysis remains available on this platform."
	} else if os.Geteuid() == 0 {
		launchError = "MedoDPI is running as root. Restart it from your normal desktop account without sudo to launch Chrome or Chromium. The manual Firefox proxy can still be used."
	}
	rows := []map[string]any{}
	for _, m := range experiment.Methods() {
		observation := experiment.BrowserObservationMethod(m.ID)
		variants := []int{}
		for v := range m.Variants {
			config := experiment.Config{Method: m.ID, Variant: v}
			if observation {
				config.Browser = &experiment.BrowserConfig{ObservationOnly: true}
			}
			if len(liveBrowserMethodRequirements(config)) == 0 {
				variants = append(variants, v)
			}
		}
		liveVariants := []int{}
		for v := range m.Variants {
			if len(experiment.LiveRequirements(experiment.Config{Method: m.ID, Variant: v})) == 0 {
				liveVariants = append(liveVariants, v)
			}
		}
		adapterAvailable := len(variants) > 0
		limitation := "No browser-originated adapter; native mode remains available"
		if len(variants) > 0 {
			limitation = "HTTPS over the owned CONNECT proxy; direct or explicitly configured local HTTP/SOCKS5 upstream. UDP/QUIC and TUN interception are not implemented. VPN remote egress needs independent endpoint evidence."
		}
		if m.ID >= 1 && m.ID <= 5 {
			limitation = "TCP segment insertion on one authorized HTTPS connection; requires Linux CAP_NET_RAW, a same-length decoy SNI and captured current TCP state. VPN runs require a routed TUN interface; local SOCKS/HTTP proxies cannot carry forged TCP packets."
		}
		if m.ID == 7 || m.ID >= 37 && m.ID <= 40 || m.ID == 51 || m.ID == 52 || m.ID == 53 {
			limitation = "TLS record operations on each supported browser ClientHello, including the manual Firefox HTTP proxy. Variants marked diagnostic can change or interrupt TLS authentication. Compatible record methods can be combined. VPN proxy chaining changes the inner browser stream; outer VPN packets require the separate transport test."
		}
		paths := []string{"DIRECT", "VPN_TUN", "VPN_PROXY"}
		if experiment.BrowserTCPMethod(m.ID) || experiment.BrowserQUICMethod(m.ID) || m.ID <= 5 || experiment.BrowserHTTPMethod(m.ID) {
			paths = []string{"DIRECT", "VPN_TUN"}
		}
		diagnostics := []int{}
		for _, variant := range variants {
			c := experiment.Config{Method: m.ID, Variant: variant}
			diagnostic, _, _ := experiment.BrowserTLSOperation(c)
			if experiment.BrowserQUICMethod(m.ID) {
				diagnostic, _ = experiment.BrowserQUICOperation(c)
			}
			if browserPacketDiagnostic(m.ID, variant) || m.ID == 24 && variant == 5 || m.ID == 28 && variant == 2 {
				diagnostic = true
			}
			if diagnostic {
				diagnostics = append(diagnostics, variant)
			}
		}
		if experiment.BrowserTCPMethod(m.ID) {
			limitation = "Linux owned-socket TCP interception requires CAP_NET_ADMIN and CAP_NET_RAW plus nftables/NFQUEUE. DIRECT or routed VPN_TUN only; selected variants may disrupt connections. Queue decisions, packet capture and page load are separate evidence."
		}
		if experiment.BrowserTCPReceiverMethod(m.ID) {
			limitation = "Linux receiver-side SYN/ACK processing on the owned browser upstream socket; DIRECT or routed VPN_TUN. Replies are modified only after reaching this host. Local delivery and induced outbound resets are recorded separately; this does not establish that upstream DPI saw the modified reply. Diagnostic variants may prevent connection establishment."
		}
		if experiment.BrowserHTTPMethod(m.ID) {
			limitation = "Cleartext HTTP GET/HEAD on the selected authorized target via DIRECT or VPN_TUN. HTTPS requests remain encrypted."
		}
		if experiment.BrowserQUICMethod(m.ID) {
			limitation = "Owned UDP relay with Chromium QUIC routing applies mutations to actual browser Initial datagrams. DIRECT or VPN_TUN only; diagnostic variants may interrupt QUIC. Peer migration and malformed UDP headers are unavailable."
		}
		if m.ID == 49 {
			limitation = liveIPv4OnlyMessage + " Offline IPv6 packet analysis remains available."
		}
		if observation {
			limitation = observationDescription(m.ID)
		}
		transport := "tcp"
		if experiment.BrowserQUICMethod(m.ID) {
			transport = "udp"
		}
		if !adapterAvailable {
			paths = []string{}
		} else if runtime.GOOS != "linux" {
			variants, paths = []int{}, []string{}
			limitation = "This browser adapter requires Linux. " + limitation
		}
		rows = append(rows, map[string]any{
			"ID": m.ID, "Name": m.Name, "BrowserTransport": transport,
			"ManualCompatible":     len(variants) > 0 && !experiment.BrowserQUICMethod(m.ID),
			"ManualTargetRequired": browserExactTarget(m.ID) || experiment.BrowserHTTPMethod(m.ID),
			"ObservationOnly":      observation, "BrowserPaths": paths, "BrowserScheme": browserMethodScheme(m.ID),
			"DiagnosticVariants": diagnostics, "NativeMode": m.TestModes, "Protocol": m.Protocol,
			"LIVEButton": len(variants) > 0, "LiveVariants": liveVariants, "BrowserVariants": variants, "BrowserCompatible": len(variants) > 0,
			"Active": "NOT_TESTED", "VPN": "NOT_TESTED", "Pipeline": "NOT_TESTED", "Limitation": limitation,
		})
	}
	outboundIfaces := []map[string]any{}
	if ifaces, ifaceErr := net.Interfaces(); ifaceErr == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			ipv4s := []string{}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP.To4()
				case *net.IPAddr:
					ip = v.IP.To4()
				}
				if ip != nil {
					ipv4s = append(ipv4s, ip.String())
				}
			}
			if len(ipv4s) > 0 {
				outboundIfaces = append(outboundIfaces, map[string]any{"Name": iface.Name, "MTU": iface.MTU, "IPv4": ipv4s})
			}
		}
	}
	return map[string]any{
		"Methods":            rows,
		"Browsers":           browser.Discover(),
		"BrowserLaunchError": launchError,
		"ProxyArchitectures": []string{"DIRECT", "VPN_TUN", "VPN_PROXY"},
		"ManualProxy":        runtime.GOOS == "linux",
		"IPVersion":          4,
		"DOHPresets":         DefaultBrowserDOHPresets,
		"OutboundInterfaces": outboundIfaces,
		"TUN":                "Browser sockets bound to the selected tunnel; capture includes loopback and tunnel. Outer VPN transport is separate.",
		"MultiMethod": map[string]any{
			"SelectionLimit":      3,
			"MinimumSelection":    2,
			"CompatibilityRoute":  "/api/v1/live/browser/multi-method/compatibility",
			"ExecutionAvailable":  true,
			"ChainSelectionLimit": experiment.MaxChainSteps,
			"ChainMethods":        []int{7, 37, 38, 39},
			"Reason":              "Ordered TLS record composition is available through Config.Chain; raw TCP and concurrent test lanes are unsupported.",
		},
	}
}

func browserExactTarget(id int) bool {
	return id >= 1 && id <= 5 || experiment.BrowserTCPMethod(id) || experiment.BrowserObservationMethod(id)
}

func browserPacketDiagnostic(method, variant int) bool {
	switch method {
	case 14, 16, 18, 19, 23:
		return true
	case 15:
		return variant != 1
	case 6:
		return variant != 1
	case 8, 11:
		return variant == 0
	case 36:
		return variant == 0 || variant == 2
	case 47:
		return variant == 5 || variant == 6 || variant == 7
	case 48:
		return variant == 4 || variant == 6 || variant == 7
	case 49:
		return variant == 4 || variant == 6 || variant == 7 || variant == 8 || variant == 10
	case 55:
		return variant >= 2 && variant <= 11 || variant == 13
	case 57:
		return variant == 14 || variant == 15
	}
	return false
}

func canonicalBrowserTarget(target *url.URL) error {
	host, err := idna.Lookup.ToASCII(target.Hostname())
	if err != nil || host == "" {
		return fmt.Errorf("invalid browser target hostname")
	}
	if port := target.Port(); port != "" {
		host = net.JoinHostPort(host, port)
	}
	target.Host = host
	return nil
}

func validateBrowserRequest(c experiment.Config) error {
	return validateBrowserRequestContext(context.Background(), c)
}

func validateBrowserRequestContext(ctx context.Context, c experiment.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.Browser == nil {
		return fmt.Errorf("browser configuration is required")
	}
	b := c.Browser
	manual := b.Browser == "manual"
	if runtime.GOOS != "linux" {
		return fmt.Errorf("Linux is required")
	}
	if c.Execution != "live" && c.Execution != "live-endpoint" {
		return fmt.Errorf("browser testing requires explicit live execution")
	}
	if !c.Confirmed || !b.Authorized {
		return fmt.Errorf("authorize browser traffic processing before starting the proxy")
	}
	if c.Trials != 1 {
		return fmt.Errorf("browser session runs exactly one correlated experiment")
	}
	if missing := liveBrowserMethodRequirements(c); len(missing) > 0 {
		return fmt.Errorf("%s", strings.Join(missing, "; "))
	}
	if b.Baseline && (c.Method != 37 || c.Variant != 2 || len(c.Chain) != 0) {
		return fmt.Errorf("unchanged-traffic baseline requires method 37 variant 2 without a chain")
	}
	if b.ObservationOnly && b.URL == "" {
		return fmt.Errorf("select an exact HTTPS endpoint for the browser observation")
	}
	if manual {
		host, port, err := net.SplitHostPort(b.Listen)
		n, portErr := strconv.Atoi(port)
		if err != nil || portErr != nil || host != "127.0.0.1" || n < 1 || n > 65535 {
			return fmt.Errorf("manual browser proxy must listen on 127.0.0.1 with a port from 1 through 65535")
		}
	} else if b.Listen != "" {
		return fmt.Errorf("a fixed proxy port is only available for a manually configured browser")
	}
	u, err := url.Parse(b.URL)
	if (experiment.BrowserHTTPMethod(c.Method) || !manual || b.URL != "") && (err != nil || u.Scheme != browserMethodScheme(c.Method) || u.Hostname() == "" || u.User != nil || u.Fragment != "") {
		return fmt.Errorf("select an authorized target using the method scheme without embedded credentials or fragment")
	}
	if err == nil && u.Hostname() != "" && (strings.Contains(u.Hostname(), ":") || strings.HasPrefix(u.Hostname(), "[")) {
		return fmt.Errorf("%s Offline IPv6 packet analysis remains available.", liveIPv4OnlyMessage)
	}
	if b.URL != "" {
		if err := canonicalBrowserTarget(u); err != nil {
			return err
		}
		b.URL = u.String()
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid target port")
		}
	}
	if b.CertificateSPKI != "" {
		pin, e := base64.StdEncoding.DecodeString(b.CertificateSPKI)
		if e != nil || len(pin) != 32 {
			return fmt.Errorf("controlled endpoint SPKI pin must be a SHA256 digest")
		}
	}
	if b.Mode != "DIRECT" && b.Mode != "VPN_PROXY" && b.Mode != "VPN_TUN" {
		return fmt.Errorf("select DIRECT, VPN_TUN, or VPN_PROXY")
	}
	if (experiment.BrowserTCPMethod(c.Method) || experiment.BrowserHTTPMethod(c.Method)) && b.Mode == "VPN_PROXY" {
		return fmt.Errorf("this adapter requires DIRECT or a routed VPN_TUN path")
	}
	if experiment.BrowserTCPMethod(c.Method) && b.URL == "" {
		return fmt.Errorf("packet TCP methods need an exact HTTPS target")
	}
	if c.Method >= 1 && c.Method <= 5 {
		if manual && b.URL == "" {
			return fmt.Errorf("raw TCP methods need an exact HTTPS target; TLS record methods support manual browsing across public HTTPS sites")
		}
		if problem := browserDecoySNIProblem(b.DecoySNI, u.Hostname()); problem != "" {
			return fmt.Errorf("%s", problem)
		}
		if b.Mode == "VPN_PROXY" {
			return fmt.Errorf("Methods 1–5 need a routed TCP/TUN path; SOCKS/HTTP proxies cannot carry packets for the remote TCP tuple")
		}
		if b.Mode == "VPN_TUN" && (b.Interface == "" || b.Interface == "any" || b.Interface == "lo") {
			return fmt.Errorf("VPN_TUN needs the name of an active tunnel interface")
		}
	}
	if b.ExpectedVPNPeer != "" {
		addr, e := netip.ParseAddr(b.ExpectedVPNPeer)
		if e != nil || addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() || b.Mode != "VPN_PROXY" {
			return fmt.Errorf("expected VPN exit address must be a public IP in VPN proxy mode")
		}
	}
	if err := validBrowserDOHURL(b.DOHURL); err != nil {
		return err
	}
	if b.OutboundInterface != "" {
		if b.Mode != "DIRECT" {
			return fmt.Errorf("outbound network interface binding is only used in DIRECT mode")
		}
		if b.OutboundInterface == "any" || b.OutboundInterface == "lo" {
			return fmt.Errorf("select a specific non-loopback network interface such as wlp8s0 or enp7s0, or leave empty for the system default route")
		}
		if _, ifaceErr := net.InterfaceByName(b.OutboundInterface); ifaceErr != nil {
			return fmt.Errorf("selected outbound interface %q was not found", b.OutboundInterface)
		}
	}
	if b.Mode == "DIRECT" && b.Proxy != "" {
		return fmt.Errorf("DIRECT mode cannot contain an upstream proxy")
	}
	if b.Mode == "VPN_PROXY" {
		p, e := url.Parse(b.Proxy)
		if e != nil || p.User != nil || (p.Scheme != "http" && p.Scheme != "socks5") || p.Hostname() != "127.0.0.1" || p.Port() == "" || p.RawQuery != "" || p.Path != "" || p.Fragment != "" || p.Opaque != "" {
			return fmt.Errorf("select an explicit credential-free local http://127.0.0.1:PORT or socks5://127.0.0.1:PORT upstream")
		}
		if n, e := strconv.Atoi(p.Port()); e != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid upstream proxy port")
		}
		if b.Provider == "" {
			return fmt.Errorf("identify the selected external VPN provider")
		}
		if manual && p.Host == b.Listen {
			return fmt.Errorf("VPN upstream must not be the manual processing proxy itself")
		}
	}
	if b.Mode == "VPN_TUN" {
		if b.Interface == "" || b.Interface == "any" || b.Interface == "lo" {
			return fmt.Errorf("select the active VPN tunnel interface")
		}
		if manual && b.URL == "" {
			if !confirmedTunnel(b.Interface) {
				return fmt.Errorf("select a confirmed active VPN tunnel interface")
			}
			return nil
		}
		u, _ := url.Parse(b.URL)
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		ips, lookupErr := lookupBrowserIPv4WithOptions(lookupCtx, u.Hostname(), b.DOHURL, "")
		if lookupErr != nil {
			return fmt.Errorf("target DNS resolution failed: %w", lookupErr)
		}
		selected, selectErr := browserDestinationIP(c, ips)
		if selectErr != nil {
			return selectErr
		}
		route, routeErr := vpn.LookupDestinationRoute(selected)
		if routeErr != nil || route.Interface != b.Interface || !confirmedTunnel(route.Interface) {
			return fmt.Errorf("destination route is not confirmed on the selected VPN tunnel interface")
		}
	} else if b.Interface != "any" && b.Interface != "lo" {
		return fmt.Errorf("select any for direct capture or lo for a local VPN proxy; no network configuration is changed")
	}
	if b.Mode == "DIRECT" && b.Interface != "any" {
		return fmt.Errorf("direct browser testing requires any to observe both proxy legs")
	}
	if manual {
		return nil
	}
	available := false
	for _, v := range browser.Discover() {
		if v.ID == b.Browser && v.Integration == "CHROMIUM_CDP" {
			available = true
		}
	}
	if !available {
		return fmt.Errorf("selected installed browser has no supported local DevTools integration")
	}
	return nil
}

const liveIPv4OnlyMessage = "Live browser connections use IPv4 only."

func liveBrowserMethodRequirements(c experiment.Config) []string {
	if err := browserIPv4Policy(c); err != nil {
		return []string{err.Error()}
	}
	return experiment.BrowserMethodRequirements(c)
}

func browserDecoySNIProblem(decoy, target string) string {
	switch {
	case target == "":
		return "Methods 1–5 need an authorized HTTPS DNS hostname so the browser can send a visible SNI."
	case net.ParseIP(target) != nil:
		return "Methods 1–5 need an authorized HTTPS DNS hostname, not an IP address, because the browser cannot send a DNS SNI for an IP address."
	case !validBrowserDecoySNI(decoy):
		return "Methods 1–5 need a valid ASCII DNS hostname as the decoy SNI."
	case len(decoy) != len(target):
		return fmt.Sprintf("The decoy SNI must be exactly %d characters to match the target hostname %q.", len(target), target)
	case strings.EqualFold(decoy, target):
		return "The decoy SNI must be different from the target hostname."
	default:
		return ""
	}
}

func validBrowserDecoySNI(host string) bool {
	if len(host) < 1 || len(host) > 253 || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

func (s *Server) runBrowserExperiment(ctx context.Context, c experiment.Config) (*experiment.Result, error) {
	m, err := experiment.MethodByID(c.Method)
	if err != nil {
		return nil, err
	}
	r := &experiment.Result{ID: capture.ID(), Method: m.ID, Name: m.Name, Config: sanitizedBrowserConfig(c), Execution: "LIVE_ACTIVE", Started: time.Now().UTC(), Trials: []experiment.Trial{}, Files: []string{}, Live: &experiment.LiveExecution{Status: "READY", Started: time.Now().UTC(), Protocol: m.Protocol, Outcome: experiment.LiveOutcome{Executed: "NOT_EXECUTED", Transmitted: "NOT_OBSERVED", Received: "NOT_MEASURED", Validated: "NOT_VALIDATED", ProtocolDesynchronization: "NOT_MEASURED"}}}
	for _, name := range browserStages {
		r.Live.Pipeline = append(r.Live.Pipeline, experiment.PipelineStage{Name: name, State: "PENDING"})
	}
	if r.Config.Browser != nil {
		r.Live.Target, r.Live.NetworkMode = r.Config.Browser.URL, r.Config.Browser.Mode
	}
	blocked := func(e error) (*experiment.Result, error) {
		r.Execution = "LIVE_BLOCKED"
		r.Outcome = "MISSING REQUIREMENTS"
		r.Classification, r.Live.Status, r.Error = r.Outcome, r.Outcome, e.Error()
		r.Assessment = experiment.Assessment{Outcome: "BROWSER_PREFLIGHT_BLOCKED", Level: "PREFLIGHT", Detail: r.Error}
		r.Live.MissingRequirements = []string{r.Error}
		r.Ended = time.Now().UTC()
		r.Live.Ended = r.Ended
		for i := range r.Live.Pipeline {
			stage := &r.Live.Pipeline[i]
			stage.State, stage.Ended, stage.Detail = "BLOCKED", r.Ended, "Browser setup did not complete."
		}
		r.Live.Pipeline[0].Detail = r.Error
		saveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return r, s.Store.PutBatchContext(saveCtx, []storage.Record{{Kind: "experiment", ID: r.ID, Body: r}})
	}
	if err = validateBrowserRequestContext(ctx, c); err != nil {
		return blocked(err)
	}
	compatibility, err := experiment.Validate(c)
	if err != nil {
		return blocked(err)
	}
	if !compatibility.Available {
		return blocked(fmt.Errorf("browser requirements: %v", compatibility.Missing))
	}
	if os.Geteuid() == 0 && c.Browser.Browser != "manual" {
		return blocked(fmt.Errorf("run MedoDPI as a normal user; use capture group permissions, browser sandbox stays enabled"))
	}
	if !s.captureMu.TryLock() {
		return blocked(fmt.Errorf("another capture operation is active"))
	}
	defer s.captureMu.Unlock()
	if st := s.Capture.Status().State; st == "capturing" || st == "loading" {
		return blocked(fmt.Errorf("stop the existing analyzer capture first"))
	}
	timeout := c.TimeoutMS
	if timeout == 0 {
		timeout = 30000
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	if len(c.Chain) > 0 {
		r.Name = "Browser TLS method chain"
	}
	if c.Browser.ObservationOnly {
		r.Name, r.Execution = observationName(c.Method), "LIVE_PASSIVE"
		r.Evidence = observationDescription(c.Method)
	} else if c.Browser.Baseline {
		r.Name, r.Execution = "Browser baseline (unchanged traffic)", "LIVE_PASSIVE"
	}
	br := &browserRun{s: s, c: c, r: r, processingReady: make(chan struct{}), path: browserPath{TrafficLayer: "BROWSER_TCP_BEFORE_VPN_ENCRYPTION", ExpectedVPNPeer: c.Browser.ExpectedVPNPeer, Mode: c.Browser.Mode, Provider: c.Browser.Provider, VPNSession: c.Browser.VPNSession, Ownership: "EXTERNALLY_MANAGED_NOT_MODIFIED", UpstreamProxy: c.Browser.Proxy, VPNPath: "NOT_VERIFIED", EndpointReceipt: "NOT_CONFIRMED", BrowserSession: capture.ID(), RunID: r.ID}, telemetry: browser.Result{Events: []browser.Event{}}}
	if experiment.BrowserTCPReceiverMethod(c.Method) {
		br.path.TrafficLayer = "BROWSER_TCP_LOCAL_RECEIVE_PATH"
		if c.Browser.Mode == "VPN_TUN" {
			br.path.TrafficLayer = "BROWSER_TCP_RECEIVE_AFTER_TUNNEL_DECRYPTION"
		}
	}
	c.Lifecycle = br
	r.Config = sanitizedBrowserConfig(c)
	result, err := s.Experiments.RunContext(runCtx, c)
	if result == nil {
		return blocked(err)
	}
	return result, err
}

func (b *browserRun) publishLocked() {
	b.r.Live.Browser = b.telemetry
	b.r.Live.NetworkPath = b.path
	if experiment.BrowserTCPMethod(b.c.Method) {
		b.r.Live.Plan = b.tcpReportsLocked()
	} else {
		b.r.Live.Plan = append([]experiment.BrowserTLSPlan(nil), b.plans...)
	}
	progress := map[string]any{"RunID": b.r.ID, "BrowserSessionID": b.path.BrowserSession, "VPNSessionID": b.path.VPNSession, "Pipeline": b.r.Live.Pipeline, "Browser": b.telemetry, "Path": b.path, "Plans": b.plans, "TCP": b.tcpReportsLocked(), "Errors": b.r.Live.Errors}
	b.s.Experiments.SetBrowserProgress(progress)
	if b.ctx != nil {
		if p, ok := b.ctx.Value(manualProxyKey{}).(*manualProxySession); ok {
			raw, _ := json.Marshal(progress)
			p.mu.Lock()
			p.progress = raw
			p.canFinish = len(b.path.Connections) > 0 && len(b.r.Live.Pipeline) > 4 && b.r.Live.Pipeline[4].State == "COMPLETED"
			p.mu.Unlock()
		}
	}
}
func (b *browserRun) stage(index int, state, detail string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := &b.r.Live.Pipeline[index]
	if state == "RUNNING" && v.Started.IsZero() {
		v.Started = time.Now().UTC()
	}
	if state == "COMPLETED" || state == "FAILED" || state == "CANCELLED" || state == "BLOCKED" {
		v.Ended = time.Now().UTC()
	}
	v.State = state
	v.Detail = detail
	b.r.Live.Status = v.Name + " " + state
	b.s.Experiments.SetLiveStage(b.r.Live.Status)
	b.publishLocked()
}

func (b *browserRun) startCapture(ctx context.Context) error {
	if err := b.s.Capture.SetContext("live", b.r.ID, b.path.VPNSession); err != nil {
		return err
	}
	// A tunnel-only capture cannot see Firefox's connection to the local proxy.
	// Capture both legs while keeping outbound sockets bound to the chosen TUN.
	iface := browserCaptureInterface(b.c.Browser)
	duration := 30
	if b.c.Browser.Browser == "manual" {
		duration = 300
	}
	if err := b.s.Capture.Start(capture.Config{Interface: iface, Filter: b.filter, Snaplen: 65535, BufferMB: 16, Duration: duration, PacketLimit: 12000}); err != nil {
		return err
	}
	b.mu.Lock()
	b.active = true
	b.mu.Unlock()
	return b.s.Capture.WaitReady(ctx)
}

func browserCaptureInterface(c *experiment.BrowserConfig) string {
	if c.Mode == "VPN_PROXY" {
		return "lo"
	}
	return "any"
}

func (b *browserRun) stopCapture(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.active {
		return nil
	}
	// Existing liveSession supplies bounded drain, decoded flow state, protocol
	// analysis, loss checks and persisted PCAP references for both phases.
	transport := "tcp"
	if experiment.BrowserQUICMethod(b.c.Method) {
		transport = "udp"
	}
	l := &liveSession{server: b.s, config: b.c, report: b.r.Live, correlation: b.r.ID, active: true, phase: b.phase, filter: b.filter, address: browser.RedactURL(b.c.Browser.URL), transport: transport}
	err := l.stopCapture(ctx)
	if captures := b.r.Live.Captures; len(captures) > 0 {
		b.r.Live.CaptureCoverage = browserCaptureCoverage(captures, b.c.Browser.Mode)
	}
	b.active = false
	return err
}

func browserCaptureCoverage(captures []experiment.LiveCapture, mode string) string {
	var phases []string
	for _, c := range captures {
		if c.FileID != "" && c.Packets > 0 {
			phases = append(phases, c.Phase)
		}
	}
	if len(phases) == 0 {
		return "No nonempty browser capture was retained."
	}
	scope := "Client-side capture"
	if mode == "VPN_PROXY" {
		scope = "Local proxy capture"
	}
	return scope + " (" + strings.Join(phases, " and ") + "). Filters may include unrelated traffic. Remote VPN egress and server or network-filter receipt require independent evidence."
}

func sanitizedBrowserConfig(c experiment.Config) experiment.Config {
	if c.Browser == nil {
		return c
	}
	v := *c.Browser
	v.URL = browser.RedactURL(v.URL)
	if u, e := url.Parse(v.Proxy); e == nil {
		u.User = nil
		u.RawQuery = ""
		u.Fragment = ""
		v.Proxy = u.String()
	} else {
		v.Proxy = "[invalid proxy]"
	}
	if v.DOHURL != "" {
		v.DOHURL = browser.RedactURL(v.DOHURL)
	}
	c.Browser = &v
	return c
}

func (b *browserRun) capturedBytes(needle []byte, client, server string) bool {
	for _, f := range b.s.Capture.Flows() {
		if f.Client != "["+targetHost(client)+"]:"+targetPort(client) || f.Server != "["+targetHost(server)+"]:"+targetPort(server) {
			continue
		}
		for _, stream := range f.Stream("first") {
			if stream.Direction != 0 || stream.Gaps > 0 || stream.Truncated {
				continue
			}
			data, err := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
			if err == nil && bytes.Contains(data, needle) {
				return true
			}
		}
	}
	return false
}

func (b *browserRun) RunBrowser(ctx context.Context, c experiment.Config, _ experiment.Method) (*experiment.Result, error) {
	b.ctx = ctx
	stop := context.AfterFunc(b.s.ctx, func() { b.s.Experiments.Cancel() })
	defer stop()
	runErr := b.run(ctx)
	if b.active {
		if err := b.stopCapture(ctx); err != nil && runErr == nil {
			runErr = err
		}
	}
	b.mu.Lock()
	finishBrowserResult(ctx, b.r, runErr)
	b.publishLocked()
	b.mu.Unlock()
	// Persist with a separate bounded context after STOP, keeping partial evidence.
	if err := b.persistResult(ctx); err != nil {
		return b.r, err
	}
	b.s.Experiments.Mu.Lock()
	b.s.Experiments.Latest = b.r
	b.s.Experiments.Mu.Unlock()
	return b.r, nil
}

func finishBrowserResult(ctx context.Context, r *experiment.Result, runErr error) {
	if runErr == nil || errors.Is(runErr, context.Canceled) && !errors.Is(runErr, context.DeadlineExceeded) {
		if ctxErr := ctx.Err(); ctxErr != nil {
			runErr = ctxErr
		}
	}
	// A fatal manual connection error is recorded before cancellation closes
	// the session. Keep that cause instead of the resulting cleanup error.
	if p, ok := ctx.Value(manualProxyKey{}).(*manualProxySession); ok {
		p.mu.Lock()
		if p.errorText != "" {
			runErr = errors.New(p.errorText)
		}
		p.mu.Unlock()
	}
	now := time.Now().UTC()
	switch {
	case runErr == nil:
		r.Outcome = "COMPLETED"
		if r.Assessment.Outcome != "" {
			r.Outcome = r.Assessment.Outcome
		}
		r.Live.Status = "COMPLETED"
	case errors.Is(runErr, context.Canceled) && !errors.Is(runErr, context.DeadlineExceeded):
		r.Error = ""
		r.Outcome, r.Live.Status = "CANCELLED", "CANCELLED"
		r.Assessment.Outcome = "CANCELLED"
		r.Assessment.ApplicationSucceeded = false
		r.Assessment.Detail = "Experiment stopped; retained observations are partial evidence."
		for i := range r.Live.Pipeline {
			stage := &r.Live.Pipeline[i]
			if stage.State == "RUNNING" || stage.State == "PENDING" {
				stage.State, stage.Detail, stage.Ended = "CANCELLED", r.Assessment.Detail, now
			}
		}
	default:
		r.Error = runErr.Error()
		if !slices.Contains(r.Live.Errors, r.Error) {
			r.Live.Errors = append(r.Live.Errors, r.Error)
		}
		r.Outcome, r.Live.Status = "FAILED", "FAILED"
		if r.Assessment.Outcome == "" {
			r.Assessment = experiment.Assessment{Outcome: "BROWSER_RUN_FAILED", Level: "CLIENT_OBSERVATION", Detail: r.Error}
		}
		for i := range r.Live.Pipeline {
			stage := &r.Live.Pipeline[i]
			if stage.State == "RUNNING" {
				stage.State, stage.Detail, stage.Ended = "FAILED", r.Error, now
			} else if stage.State == "PENDING" {
				stage.State, stage.Detail, stage.Ended = "BLOCKED", "Not run because an earlier operation failed: "+r.Error, now
			}
		}
	}
	r.Classification = r.Outcome
	r.Ended, r.Live.Ended = now, now
}

// Storage acquisition must respect STOP; saving partial evidence afterward has
// its own bounded context so unavailable storage cannot keep the test running.
func (b *browserRun) persistResult(ctx context.Context) error {
	err := b.s.Store.PutBatchContext(ctx, []storage.Record{{Kind: "experiment", ID: b.r.ID, Body: b.r}})
	if err == nil || ctx.Err() == nil {
		return err
	}
	b.mu.Lock()
	if b.r.Outcome != "FAILED" && b.r.Live.Status != "FAILED" {
		finishBrowserResult(ctx, b.r, nil)
		b.publishLocked()
	}
	b.mu.Unlock()
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return b.s.Store.PutBatchContext(saveCtx, []storage.Record{{Kind: "experiment", ID: b.r.ID, Body: b.r}})
}

func (b *browserRun) run(ctx context.Context) error {
	if experiment.BrowserQUICMethod(b.c.Method) {
		return b.runQUIC(ctx)
	}
	address := "127.0.0.1:0"
	manual := b.c.Browser.Browser == "manual"
	b.r.Live.Target = browser.RedactURL(b.c.Browser.URL)
	b.r.Live.NetworkMode = b.c.Browser.Mode
	b.stage(0, "RUNNING", "Checking the IPv4 destination and local proxy before capture")
	if manual {
		address = b.c.Browser.Listen
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return err
	}
	b.acceptReady = make(chan struct{})
	proxy := &http.Server{ReadHeaderTimeout: 3 * time.Second, Handler: http.HandlerFunc(b.handleCONNECT)}
	defer proxy.Close()
	serveDone := make(chan struct{})
	go func() { defer close(serveDone); _ = proxy.Serve(listener) }()
	defer func() { _ = proxy.Close(); <-serveDone }()
	stop := context.AfterFunc(ctx, func() { _ = proxy.Close(); _ = listener.Close() })
	defer stop()
	port := targetPort(listener.Addr().String())
	if b.c.Browser.Mode == "VPN_PROXY" {
		upstream, _ := url.Parse(b.c.Browser.Proxy)
		b.filter = "tcp and (port " + port + " or (host 127.0.0.1 and port " + upstream.Port() + "))"
		b.path.DNS = "Local IPv4 resolver; verified numeric IPv4 destinations passed to the selected HTTP/SOCKS5 proxy"
	} else if manual && b.c.Browser.URL == "" {
		b.filter = "tcp and (port " + port + " or port 443)"
		if strings.EqualFold(b.c.Browser.DOHURL, "auto") {
			b.path.DNS = "Auto IPv4 DNS (system with IP-literal DoH fallback); checked public IPv4 destination pinned separately for each CONNECT"
		} else if b.c.Browser.DOHURL != "" {
			b.path.DNS = "DoH IPv4 resolver (" + b.c.Browser.DOHURL + "); checked public IPv4 destination pinned separately for each CONNECT"
		} else {
			b.path.DNS = "Local IPv4 resolver; checked public IPv4 destination pinned separately for each CONNECT"
		}
	} else {
		u, _ := url.Parse(b.c.Browser.URL)
		ips, e := lookupBrowserIPv4WithOptions(ctx, u.Hostname(), b.c.Browser.DOHURL, browserOutboundInterface(b.c.Browser))
		if e != nil {
			return fmt.Errorf("target DNS resolution failed: %w", e)
		}
		b.directIP, e = browserDestinationIP(b.c, ips)
		if e != nil {
			return e
		}
		if strings.EqualFold(b.c.Browser.DOHURL, "auto") {
			b.path.DNS = "Auto IPv4 DNS (system with DoH fallback) selected " + b.directIP
		} else if b.c.Browser.DOHURL != "" {
			b.path.DNS = "DoH IPv4 resolver (" + b.c.Browser.DOHURL + ") selected " + b.directIP
		} else {
			b.path.DNS = "Local IPv4 resolver selected " + b.directIP
		}
		b.path.Route, _ = vpn.LookupDestinationRoute(b.directIP)
		if b.c.Browser.Mode == "VPN_TUN" {
			route, routeErr := vpn.LookupDestinationRoute(b.directIP)
			if routeErr != nil || route.Interface != b.c.Browser.Interface {
				return fmt.Errorf("selected VPN interface does not match the kernel route to this endpoint")
			}
			b.path.Route = route
			b.path.VPNPath = "KERNEL_ROUTE_USES_SELECTED_TUN_INTERFACE; remote VPN exit remains unverified"
		}
		targetPort := u.Port()
		if targetPort == "" {
			targetPort = browserDefaultPort(u.Scheme)
		}
		b.filter = "tcp and (port " + port + " or port 443 or (host " + b.directIP + " and port " + targetPort + "))"
		if browserExactTarget(b.c.Method) {
			b.filter = "tcp and (port " + port + " or (host " + b.directIP + " and port " + targetPort + "))"
		}
	}
	// Port predicates cannot match noninitial fragments, and a plain TCP BPF
	// predicate can miss IPv6 extension chains. Retain those candidate packets
	// as IP evidence too; socket interception remains restricted by session mark.
	if b.c.Method == 48 {
		b.filter = "(" + b.filter + ") or (ip and (ip[6:2] & 0x3fff != 0))"
	}
	if b.c.Method == 49 {
		b.filter = "(" + b.filter + ") or ip6"
	}
	b.phase = "original"
	b.stage(0, "RUNNING", "Waiting for the browser connection on the local IPv4 proxy")
	if err = b.startCapture(ctx); err != nil {
		return err
	}
	b.r.Live.Interface = browserCaptureInterface(b.c.Browser)
	b.r.Live.Filter = b.filter
	if experiment.BrowserTCPMethod(b.c.Method) {
		interceptor, startErr := experiment.StartBrowserTCPInterceptor(ctx, b.c)
		if startErr != nil {
			return startErr
		}
		b.mu.Lock()
		b.tcpInterceptor = interceptor
		b.mu.Unlock()
		defer interceptor.Close()
	}
	close(b.acceptReady)
	target, _ := url.Parse(b.c.Browser.URL)
	q := target.Query()
	q.Set("__medodpi_run", b.r.ID)
	target.RawQuery = q.Encode()
	var result browser.Result
	if manual {
		result, err = b.observeManualProxy(ctx, listener.Addr().String())
	} else {
		result, err = browser.Run(ctx, browser.LaunchConfig{ID: b.c.Browser.Browser, SessionID: b.path.BrowserSession, URL: target.String(), Proxy: "http://" + listener.Addr().String(), Headless: b.c.Browser.Headless, CertificateSPKI: b.c.Browser.CertificateSPKI, OnEvent: func(event browser.Event) {
			b.mu.Lock()
			if len(b.telemetry.Events) < 4096 {
				b.telemetry.Events = append(b.telemetry.Events, event)
			}
			b.publishLocked()
			b.mu.Unlock()
		}})
	}
	// Browser exit closes owned tunnel sockets; wait for handlers before accessing
	// their plans and counters. Cancellation never touches an external VPN.
	_ = listener.Close()
	_ = proxy.Close()
	b.cancelTunnels()
	b.workers.Wait()
	if b.tcpInterceptor != nil {
		if cleanupErr := b.tcpInterceptor.Close(); cleanupErr != nil {
			return cleanupErr
		}
	}
	b.mu.Lock()
	b.telemetry = result
	if err != nil {
		b.telemetry.Error = err.Error()
	}
	b.publishLocked()
	b.mu.Unlock()
	if manual && err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// A browser/application rejection does not erase a completed method
		// operation. Retain result capture and assess the evidence separately.
		b.mu.Lock()
		b.r.Live.Errors = append(b.r.Live.Errors, "Browser: "+err.Error())
		b.mu.Unlock()
	}
	if len(b.plans) == 0 && len(b.methodPlans) == 0 && len(b.httpPlans) == 0 && !experiment.BrowserTCPMethod(b.c.Method) {
		if manual && ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("browser never supplied eligible input to the processing path")
	}
	if b.r.Live.Pipeline[4].State != "COMPLETED" || len(b.path.Connections) == 0 {
		return fmt.Errorf("browser method execution did not complete on the selected upstream path")
	}
	b.stage(5, "RUNNING", "Capturing browser responses and method output")
	if err = b.stopCapture(ctx); err != nil {
		return err
	}
	b.stage(5, "COMPLETED", "Actual result PCAP retained")
	analysisDetail := "Comparing captured upstream bytes with the approved candidate"
	if experiment.BrowserTCPReceiverMethod(b.c.Method) {
		analysisDetail = "Correlating captured replies with local receiver verdicts"
	} else if b.c.Browser.ObservationOnly || b.c.Browser.Baseline {
		analysisDetail = "Checking for the unchanged TLS record on the upstream connection"
	}
	if !manual {
		analysisDetail += " and checking browser events"
	}
	b.stage(6, "RUNNING", analysisDetail)
	var observed *browserObservation
	if b.c.Browser.ObservationOnly {
		observed, err = b.browserObservation(ctx)
		if err != nil {
			return err
		}
		b.r.MethodObservations = observed
	}
	b.mu.Lock()
	matched := b.resultHasCandidate()
	b.path.MethodBytesCaptured = matched
	b.path.VerifiedAt = time.Now().UTC()
	b.r.Live.Outcome.Executed = browserExecutionLabel(b.c.Browser)
	if matched && experiment.BrowserTCPReceiverMethod(b.c.Method) {
		b.r.Live.Outcome.Transmitted = "LOCAL_RECEIVER_VERDICT_VERIFIED; REMOTE_TRANSMISSION_NOT_INFERRED"
		b.r.Live.Outcome.Validated = "RECEIVER_METHOD_OPERATION_OBSERVED"
	} else if matched {
		b.r.Live.Outcome.Transmitted = "PACKET_TRANSMISSION_VERIFIED_AT_CLIENT"
		b.r.Live.Outcome.Validated = "METHOD_OPERATION_OBSERVED"
		if observed != nil || b.c.Browser.Baseline {
			b.r.Live.Outcome.Validated = "UNCHANGED_TRAFFIC_OBSERVED"
		}
	}
	for _, event := range result.Events {
		if event.Name == "RESPONSE_RECEIVED" && event.ResourceType == "Document" && event.ReceiptRun == b.r.ID && net.ParseIP(event.ReceiptPeer) != nil {
			b.path.ObservedEndpointPeer = event.ReceiptPeer
			b.path.EndpointReceipt = "ENDPOINT_RECEIPT_CONFIRMED"
			b.r.Live.Outcome.Received = "ENDPOINT_RECEIPT_CONFIRMED"
		}
	}
	assessBrowserEgress(&b.path, matched)
	pageLoaded := result.MainDocumentLoaded && result.PageLoadCompleted && result.MainDocumentStatus >= 200 && result.MainDocumentStatus < 400
	pageOutcome := "PAGE_NOT_LOADED_AFTER_METHOD; FILTERING_CAUSE_UNCONFIRMED"
	if b.c.Browser.Baseline {
		pageOutcome = "BASELINE_PAGE_NOT_LOADED; FILTERING_CAUSE_UNCONFIRMED"
	}
	if pageLoaded {
		pageOutcome = "PAGE_LOADED_AFTER_METHOD; DPI_CAUSATION_UNVERIFIED"
		if b.c.Browser.Baseline {
			pageOutcome = "BASELINE_PAGE_LOADED; NO_METHOD_APPLIED"
		}
	}
	if (b.c.Method >= 1 && b.c.Method <= 5 || experiment.BrowserTCPMethod(b.c.Method)) && !matched && pageLoaded {
		pageOutcome = "PAGE_LOADED; METHOD_PACKET_CAPTURE_NOT_CONFIRMED"
	}
	b.r.Live.Outcome.Detail = fmt.Sprintf("%s. Main document response: %t (HTTP %d); page load event: %t. A loaded page is an observed result, not proof that DPI was bypassed.", pageOutcome, result.MainDocumentLoaded, result.MainDocumentStatus, result.PageLoadCompleted)
	if experiment.BrowserTCPReceiverMethod(b.c.Method) {
		b.r.Live.Outcome.Detail += " Genuine inbound SYN/ACK capture and local queue delivery are recorded separately from wire transmission. Reply changes occur after arrival at this host; induced resets are counted only when observed on the owned outbound socket."
	}
	level := "CLIENT_CAPTURE_AND_BROWSER_TELEMETRY"
	if manual {
		level, pageLoaded = "CLIENT_CAPTURE_ONLY", false
		pageOutcome = "MANUAL_BROWSER_RESULT_NOT_MEASURED"
		b.r.Live.Outcome.Detail = "Check the website in Firefox. The proxy cannot measure whether the encrypted page loaded."
	}
	if observed != nil {
		if !manual {
			pageOutcome = "PAGE_NOT_LOADED_DURING_PASSIVE_OBSERVATION"
			if pageLoaded {
				pageOutcome = "PAGE_LOADED_DURING_PASSIVE_OBSERVATION"
			}
		}
		b.r.Live.Outcome.Detail = strings.TrimSuffix(observed.Scope, ".") + ". " + observed.Detail
	}
	b.r.Assessment = experiment.Assessment{Outcome: pageOutcome, Level: level, ApplicationSucceeded: pageLoaded, Detail: b.r.Live.Outcome.Detail}
	b.mu.Unlock()
	if !matched {
		if observed != nil || b.c.Browser.Baseline {
			return fmt.Errorf("capture did not confirm the unchanged TLS record on every upstream connection")
		}
		return fmt.Errorf("selected method operation was not confirmed by capture and delivery evidence")
	}
	verifiedDetail := "Actual browser method bytes observed; webpage and VPN results remain separate"
	if observed != nil || b.c.Browser.Baseline {
		verifiedDetail = "Captured the unchanged browser TLS record on the proxy's upstream connection"
	}
	if experiment.BrowserTCPReceiverMethod(b.c.Method) {
		verifiedDetail = "Genuine reply captured and receiver verdict applied; local modification is separate from remote wire transmission"
	}
	b.stage(6, "COMPLETED", verifiedDetail)
	b.stage(7, "RUNNING", "Saving the correlated browser/method/capture report")
	if err = b.persistResult(ctx); err != nil {
		return err
	}
	b.stage(7, "COMPLETED", "Saved report available to the existing authenticated GUI and JSON export")
	return nil
}

func browserExecutionLabel(c *experiment.BrowserConfig) string {
	switch {
	case c.ObservationOnly:
		return "OBSERVATION_ONLY"
	case c.Baseline:
		return "BASELINE_TRAFFIC_RELAYED_UNCHANGED"
	default:
		return "METHOD_EXECUTED"
	}
}

func (b *browserRun) resultHasCandidate() bool {
	if len(b.r.Live.Captures) < 2 {
		return false
	}
	if experiment.BrowserTCPMethod(b.c.Method) {
		return b.tcpResultHasCandidate()
	}
	if len(b.methodPlans) > 0 {
		for _, plan := range b.methodPlans {
			if !b.methodRawObserved(plan) {
				return false
			}
			for i := range b.path.Connections {
				if b.path.Connections[i].OutboundLocal == plan.Client && b.path.Connections[i].OutboundRemote == plan.Server {
					b.path.Connections[i].CandidateCaptured = true
				}
			}
		}
		return true
	}
	// The outbound tuple is recorded by the proxy. Require bytes on that leg,
	// not the unmodified browser-to-processing-proxy leg.
	flows := b.s.Capture.Flows()
	allCaptured := len(b.path.Connections) > 0
	for i := range b.path.Connections {
		connection := &b.path.Connections[i]
		connection.CandidateCaptured = false
		for _, f := range flows {
			if f.Client != "["+targetHost(connection.OutboundLocal)+"]:"+targetPort(connection.OutboundLocal) ||
				f.Server != "["+targetHost(connection.OutboundRemote)+"]:"+targetPort(connection.OutboundRemote) {
				continue
			}
			for _, stream := range f.Stream("first") {
				// A retained prefix can prove these exact ClientHello bytes even
				// when later application data exceeds the stream retention limit.
				if stream.Direction != 0 {
					continue
				}
				data, e := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
				if e != nil {
					continue
				}
				for _, plan := range b.plans {
					if plan.CandidateSHA256 == connection.CandidateSHA256 && connection.BytesWritten == len(plan.Candidate) && bytes.Contains(data, plan.Candidate) {
						connection.CandidateCaptured = true
					}
				}
				for _, plan := range b.httpPlans {
					if plan.CandidateSHA256 == connection.CandidateSHA256 && connection.BytesWritten == len(plan.Candidate) && bytes.Contains(data, plan.Candidate) {
						connection.CandidateCaptured = true
					}
				}
			}
		}
		if !connection.CandidateCaptured {
			allCaptured = false
		}
	}
	if b.c.Browser != nil && b.c.Browser.Browser == "manual" && len(b.path.Connections) > 1 {
		// In a multi-connection manual Firefox session, require the primary
		// measured connection to be confirmed on the wire rather than failing
		// the entire report because an unrelated background socket closed early.
		return b.path.Connections[0].CandidateCaptured
	}
	return allCaptured
}

func (b *browserRun) methodRawObserved(plan experiment.RawTCPPlan) bool {
	if len(plan.Packets) == 0 {
		return false
	}
	clientIP, _, e1 := net.SplitHostPort(plan.Client)
	serverIP, _, e2 := net.SplitHostPort(plan.Server)
	if e1 != nil || e2 != nil {
		return false
	}
	matched := make([]bool, len(plan.Packets))
	remaining := len(plan.Packets)
	for off := 0; ; off += 2000 {
		rows, count, err := b.s.Capture.Packets("tcp", 0, off, 2000)
		if err != nil {
			return false
		}
		for _, got := range rows {
			if got.Source != clientIP || got.Destination != serverIP || got.IPVersion != 4 || got.Truncated || got.Fragmented {
				continue
			}
			decoded := gopacket.NewPacket(got.Raw, layers.LinkType(got.LinkType), gopacket.DecodeOptions{NoCopy: true})
			tcp, ok := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP)
			if !ok {
				continue
			}
			for idx, raw := range plan.Packets {
				if matched[idx] || len(raw) < 40 {
					continue
				}
				ihl := int(raw[0]&0x0f) * 4
				if ihl < 20 || len(raw) < ihl+20 {
					continue
				}
				hlen := int(raw[ihl+12]>>4) * 4
				if hlen < 20 || len(raw) < ihl+hlen {
					continue
				}
				// Linux may assign the IPv4 ID and repair its checksum. TCP
				// flags, window, options and checksum must still match the plan.
				if got.TTL == raw[8] && bytes.Equal(tcp.Contents, raw[ihl:ihl+hlen]) && bytes.Equal(tcp.Payload, raw[ihl+hlen:]) {
					matched[idx] = true
					remaining--
					if remaining == 0 {
						return true
					}
					break
				}
			}
		}
		if off+len(rows) >= count || len(rows) == 0 {
			return false
		}
	}
}

func assessBrowserEgress(path *browserPath, matched bool) {
	// A functioning upstream proxy does not establish remote encrypted VPN egress.
	path.VPNPath = "NOT_VERIFIED: independent VPN egress/endpoint correlation is required"
	path.EgressEvidence = "NOT_MEASURED: configure the expected VPN exit IP and use a controlled HTTPS endpoint returning X-Medo-Run-ID and X-Medo-Peer-IP"
	if path.Mode == "VPN_PROXY" && path.ExpectedVPNPeer != "" {
		expected, e1 := netip.ParseAddr(path.ExpectedVPNPeer)
		observed, e2 := netip.ParseAddr(path.ObservedEndpointPeer)
		if e1 == nil && e2 == nil && expected.IsGlobalUnicast() && !expected.IsPrivate() && !expected.IsLoopback() && expected.Unmap() == observed.Unmap() && matched && path.UpstreamConnected && path.EndpointReceipt == "ENDPOINT_RECEIPT_CONFIRMED" {
			path.EgressEvidence = "EXPECTED_VPN_EXIT_CONFIRMED_BY_CONTROLLED_HTTPS_ENDPOINT"
			path.VPNPath = "VPN_PATH_VERIFIED_AT_ENDPOINT: captured method output used the selected proxy; the controlled HTTPS document receipt matches this run and configured VPN exit IP. Encrypted tunnel internals and DNS beyond the proxy were not observed."
		} else {
			path.EgressEvidence = "NOT_VERIFIED: expected exit IP was not confirmed by the correlated controlled endpoint receipt"
		}
	}
	if path.Mode == "DIRECT" {
		path.VPNPath = "SYSTEM_ROUTE: no explicit upstream proxy; an existing system VPN or transparent proxy may still carry this traffic"
		path.EgressEvidence = "No VPN-free path was established. Compare baseline and method on the same actual network path."
	}
	if path.Mode == "VPN_TUN" {
		path.VPNPath = "ROUTE_VERIFIED_TO_SELECTED_TUN_INTERFACE; remote VPN exit and ISP DPI result are not independently verified"
		path.EgressEvidence = "Kernel route and bound interface were checked locally; controlled endpoint egress receipt is unavailable unless the destination provides one."
	}
}
