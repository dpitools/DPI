package server

import (
	"bytes"
	"context"
	"encoding/json"
	"golang.org/x/net/idna"
	"medodpi/internal/experiment"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBrowserCapabilityMatrixHasExactlyAuthoritative57Methods(t *testing.T) {
	rows := browserCapabilities()["Methods"].([]map[string]any)
	if len(rows) != 57 {
		t.Fatal(len(rows))
	}
	for i, method := range experiment.Methods() {
		if rows[i]["ID"] != method.ID || rows[i]["Name"] != method.Name {
			t.Fatal("duplicated or drifted method registry")
		}
	}
	if rows[0]["LIVEButton"] != (runtime.GOOS == "linux") || rows[12]["LIVEButton"] != (runtime.GOOS == "linux") || rows[12]["ObservationOnly"] != true || rows[36]["LIVEButton"] != (runtime.GOOS == "linux") {
		t.Fatal("browser live availability does not match registered browser adapters")
	}
	for id := 1; id <= 5; id++ {
		c := experiment.Config{Method: id, Variant: 0}
		if missing := experiment.BrowserMethodRequirements(c); len(missing) != 0 {
			t.Fatalf("method %d missing browser operation: %v", id, missing)
		}
	}
}

func TestBrowserCapabilitiesDeclareTransportPathsAndDiagnostics(t *testing.T) {
	rows := browserCapabilities()["Methods"].([]map[string]any)
	contains := func(values []int, want int) bool {
		for _, value := range values {
			if value == want {
				return true
			}
		}
		return false
	}
	for _, row := range rows {
		id := row["ID"].(int)
		variants := row["BrowserVariants"].([]int)
		if id == 42 || id == 29 || id == 30 || id == 43 || id == 44 {
			if len(variants) > 0 || row["BrowserCompatible"] != false {
				t.Fatalf("unsupported browser operation exposed: %+v", row)
			}
		}
		if experiment.BrowserQUICMethod(id) && row["BrowserTransport"] != "udp" {
			t.Fatalf("QUIC transport not declared: %+v", row)
		}
		if runtime.GOOS != "linux" {
			if len(variants) != 0 || row["LIVEButton"] != false || row["ManualCompatible"] != false {
				t.Fatal("non-Linux host advertised unavailable browser execution")
			}
			continue
		}
		if len(variants) == 0 {
			continue
		}
		paths := row["BrowserPaths"].([]string)
		if experiment.BrowserTCPMethod(id) || experiment.BrowserHTTPMethod(id) || experiment.BrowserQUICMethod(id) || id <= 5 {
			if len(paths) != 2 || paths[0] != "DIRECT" || paths[1] != "VPN_TUN" {
				t.Fatalf("invalid routed adapter paths: %+v", row)
			}
		}
		diagnostics := row["DiagnosticVariants"].([]int)
		if experiment.BrowserTCPReceiverMethod(id) {
			if !row["ManualCompatible"].(bool) || !strings.Contains(row["Limitation"].(string), "after reaching this host") {
				t.Fatalf("receiver path or boundary missing: %+v", row)
			}
			for _, variant := range variants {
				want := id != 17 && !(id == 15 && variant == 1)
				if contains(diagnostics, variant) != want {
					t.Fatalf("receiver diagnostic status differs: %+v", row)
				}
			}
		}
		for _, variant := range variants {
			if experiment.BrowserQUICMethod(id) {
				diagnostic, _ := experiment.BrowserQUICOperation(experiment.Config{Method: id, Variant: variant})
				if contains(diagnostics, variant) != diagnostic {
					t.Fatalf("QUIC diagnostic status differs from planner: %+v", row)
				}
			}
		}
	}
}

func TestLiveBrowserOnlyOffersIPv4MethodsWhileRetainingOfflineIPv6Methods(t *testing.T) {
	rows := browserCapabilities()["Methods"].([]map[string]any)
	for _, methodID := range []int{49} {
		row := rows[methodID-1]
		if got := row["BrowserVariants"].([]int); len(got) != 0 {
			t.Errorf("IPv6-only method %d should not be offered to the IPv4 live adapter: %v", methodID, got)
		}
		if row["ManualCompatible"] != false || row["LIVEButton"] != false {
			t.Errorf("IPv6-only method %d should be clearly unavailable for live browsing: %+v", methodID, row)
		}
		if !strings.Contains(row["Limitation"].(string), "Offline IPv6 packet analysis remains available") {
			t.Errorf("IPv6 live limitation missing retained offline-analysis guidance: %+v", row)
		}
	}
	for _, test := range []struct {
		name   string
		config experiment.Config
	}{
		{"IPv6 packet method", experiment.Config{Method: 49, Variant: 0}},
		{"IPv6 MSS method", experiment.Config{Method: 57, Variant: 1}},
		{"IPv6 UDP variant", experiment.Config{Method: 50, Variant: 1}},
		{"IPv6 TCP research override", experiment.Config{Method: 57, Variant: 0, TCPResearch: &experiment.TCPResearchConfig{IPVersion: 6}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if requirements := liveBrowserMethodRequirements(test.config); len(requirements) == 0 || !strings.Contains(requirements[0], liveIPv4OnlyMessage) {
				t.Fatalf("IPv6 live config wasn't rejected explicitly: %v", requirements)
			}
		})
	}
	for _, methodID := range []int{48, 57} {
		if requirements := liveBrowserMethodRequirements(experiment.Config{Method: methodID, Variant: 0}); len(requirements) > 0 && strings.Contains(requirements[0], liveIPv4OnlyMessage) {
			t.Errorf("IPv4-capable method %d was disabled: %v", methodID, requirements)
		}
	}
	if len(experiment.Methods()) != 57 {
		t.Fatalf("IPv4 live restriction damaged offline method registry: got %d methods", len(experiment.Methods()))
	}

	canonicalIDN, err := idna.Lookup.ToASCII("bücher.de")
	if err != nil {
		t.Fatal(err)
	}
	if got := browserDecoySNIProblem(strings.Repeat("x", len(canonicalIDN)), canonicalIDN); got != "" {
		t.Fatalf("IDN decoy should match the browser's ASCII SNI length: %s (%d): %s", canonicalIDN, len(canonicalIDN), got)
	}
}

func TestCanonicalBrowserTarget(t *testing.T) {
	target, err := url.Parse("https://b\u00fccher.de:8443/test?q=a%20b")
	if err != nil {
		t.Fatal(err)
	}
	if err := canonicalBrowserTarget(target); err != nil {
		t.Fatal(err)
	}
	if target.String() != "https://xn--bcher-kva.de:8443/test?q=a%20b" {
		t.Fatalf("unexpected browser target %s", target)
	}
}

func TestManualBrowserPreflightRejectsIPv6Targets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser execution requires Linux")
	}
	c := experiment.Config{Method: 39, Trials: 1, Execution: "live", Confirmed: true, Browser: &experiment.BrowserConfig{
		Browser: "manual", Listen: "127.0.0.1:18080", URL: "https://[2001:db8::1]/", Mode: "DIRECT", Interface: "any", Authorized: true,
	}}
	if err := validateBrowserRequest(c); err == nil || !strings.Contains(err.Error(), liveIPv4OnlyMessage) {
		t.Fatalf("IPv6 live browser target not rejected with a useful reason: %v", err)
	}
}

func TestBrowserMethodOneToFiveDecoySNIExplainsExactRequirements(t *testing.T) {
	for _, test := range []struct {
		name, decoy, target, want string
	}{
		{name: "needs authorized hostname", decoy: "xxxxxxx.xxxx", want: "authorized HTTPS DNS hostname"},
		{name: "no SNI for IPv4 literal", decoy: "xxx.x.x.x", target: "192.0.2.10", want: "not an IP address"},
		{name: "invalid decoy syntax", decoy: "bad..name...", target: "example.test", want: "valid ASCII DNS hostname"},
		{name: "wrong character count", decoy: "short", target: "example.test", want: "exactly 12 characters"},
		{name: "not a distinct hostname", decoy: "Example.Test", target: "example.test", want: "different from the target"},
		{name: "valid decoy", decoy: "xxxxxxx.xxxx", target: "example.test"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := browserDecoySNIProblem(test.decoy, test.target)
			if (test.want == "" && got != "") || (test.want != "" && !strings.Contains(got, test.want)) {
				t.Fatalf("browserDecoySNIProblem(%q, %q) = %q, want %q", test.decoy, test.target, got, test.want)
			}
		})
	}
}

func TestBrowserMultiMethodCompatibilityAPIUsesCompositionContract(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := httptest.NewRequest("POST", "/api/v1/live/browser/multi-method/compatibility", bytes.NewBufferString(`{"Methods":[37,39],"Strategy":"AUTO"}`))
	r.Host = "localhost"
	r.Header.Set("X-Medo-Token", s.Token)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var result experiment.BrowserMultiMethodCompatibility
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preflight: %d %s", w.Code, w.Body.String())
	}
	if result.Status != "COMPATIBLE" || !result.ExecutionAvailable || result.ProposedStrategy != "SIMULTANEOUS_COMPATIBLE_ACTIVE" {
		t.Fatalf("browser composition contract unavailable: %+v", result)
	}
	r = httptest.NewRequest("POST", "/api/v1/live/browser/multi-method/compatibility", bytes.NewBufferString(`{"Methods":[37,37],"Strategy":"AUTO"}`))
	r.Host = "localhost"
	r.Header.Set("X-Medo-Token", s.Token)
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("duplicate method selection accepted: %d %s", w.Code, w.Body.String())
	}
}

func TestBrowserPreflightBlocksUnsupportedAndUnscopedRequests(t *testing.T) {
	valid := func() experiment.Config {
		return experiment.Config{Method: 37, Variant: 1, Trials: 1, Execution: "live", Confirmed: true, Browser: &experiment.BrowserConfig{Browser: "chromium", URL: "https://example.test/", Mode: "VPN_PROXY", Proxy: "socks5://127.0.0.1:10808", Provider: "external", Interface: "lo", Authorized: true}}
	}
	for _, change := range []func(*experiment.Config){
		func(c *experiment.Config) { c.Method = 13 },
		func(c *experiment.Config) { c.Browser.Authorized = false },
		func(c *experiment.Config) { c.Browser.Proxy = "http://192.0.2.1:10808" },
		func(c *experiment.Config) { c.Browser.Proxy = "http://user:password@127.0.0.1:10808" },
		func(c *experiment.Config) { c.Browser.URL = "http://example.test" },
		func(c *experiment.Config) { c.Browser.Mode = "TUN" },
		func(c *experiment.Config) { c.Browser.Proxy = "socks5://127.0.0.1:0" },
		func(c *experiment.Config) { c.Browser.Proxy = "http://127.0.0.1:65536" },
		func(c *experiment.Config) { c.Browser.Proxy = "http://127.0.0.1:10808#ignored" },
	} {
		c := valid()
		change(&c)
		if validateBrowserRequest(c) == nil {
			t.Fatal("invalid browser request accepted")
		}
	}
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := valid()
	c.Method = 13
	r, err := s.runExperiment(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Execution != "LIVE_BLOCKED" || r.Live.Outcome.Executed != "NOT_EXECUTED" || len(r.Live.Pipeline) != 8 {
		t.Fatal("invalid pipeline report")
	}
	raw, err := s.Store.Get("experiment", r.ID)
	if err != nil || !json.Valid(raw) {
		t.Fatal("blocked browser evidence not persisted")
	}
}

func TestBrowserEgressRequiresCorrelatedReceiptAndCapturedOutput(t *testing.T) {
	valid := browserPath{Mode: "VPN_PROXY", ExpectedVPNPeer: "8.8.8.8", ObservedEndpointPeer: "8.8.8.8", UpstreamConnected: true, EndpointReceipt: "ENDPOINT_RECEIPT_CONFIRMED"}
	assessBrowserEgress(&valid, true)
	if !strings.HasPrefix(valid.VPNPath, "VPN_PATH_VERIFIED_AT_ENDPOINT:") {
		t.Fatal(valid)
	}
	for _, change := range []func(*browserPath){
		func(p *browserPath) { p.ObservedEndpointPeer = "1.1.1.1" },
		func(p *browserPath) { p.EndpointReceipt = "NOT_CONFIRMED" },
		func(p *browserPath) { p.UpstreamConnected = false },
		func(p *browserPath) { p.ExpectedVPNPeer = "" },
		func(p *browserPath) { p.ExpectedVPNPeer = "127.0.0.1"; p.ObservedEndpointPeer = "127.0.0.1" },
	} {
		p := valid
		change(&p)
		assessBrowserEgress(&p, true)
		if !strings.HasPrefix(p.VPNPath, "NOT_VERIFIED") {
			t.Fatal("insufficient VPN evidence accepted", p)
		}
	}
	assessBrowserEgress(&valid, false)
	if !strings.HasPrefix(valid.VPNPath, "NOT_VERIFIED") {
		t.Fatal("no captured method output", valid)
	}
	valid.Mode = "DIRECT"
	assessBrowserEgress(&valid, true)
	if !strings.HasPrefix(valid.VPNPath, "SYSTEM_ROUTE:") {
		t.Fatal(valid)
	}
}

func TestBrowserStageProgressPreservesStartTime(t *testing.T) {
	started := time.Now().Add(-time.Second).UTC()
	b := browserRun{
		s: &Server{Experiments: &experiment.Manager{}},
		r: &experiment.Result{Live: &experiment.LiveExecution{Pipeline: []experiment.PipelineStage{{
			Name: "EXECUTE", State: "RUNNING", Started: started,
		}}}},
	}
	b.stage(0, "RUNNING", "Opening the selected upstream path")
	if got := b.r.Live.Pipeline[0].Started; !got.Equal(started) {
		t.Fatalf("progress update reset stage start time: %v -> %v", started, got)
	}
	b.stage(0, "COMPLETED", "Method sent")
	stage := b.r.Live.Pipeline[0]
	if !stage.Started.Equal(started) || stage.Ended.Sub(stage.Started) < time.Second {
		t.Fatalf("stage duration lost earlier work: %+v", stage)
	}
}
