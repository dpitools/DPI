package server

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestBrowserMethods01To20Capabilities(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux browser capabilities")
	}
	rows := browserCapabilities()["Methods"].([]map[string]any)
	for id := 1; id <= 20; id++ {
		t.Run(fmt.Sprintf("method_%02d", id), func(t *testing.T) {
			row := rows[id-1]
			passive := id == 12 || id == 13
			if row["BrowserCompatible"] != true || row["ManualCompatible"] != true || len(row["BrowserVariants"].([]int)) == 0 || row["ObservationOnly"] != passive {
				t.Fatalf("missing or mislabelled adapter for %d: %v", id, row)
			}
			paths := row["BrowserPaths"].([]string)
			if len(paths) < 2 || paths[0] != "DIRECT" || paths[1] != "VPN_TUN" {
				t.Fatal(paths)
			}
			for _, variant := range row["BrowserVariants"].([]int) {
				c := experiment.Config{Method: id, Variant: variant, Trials: 1, TimeoutMS: 300000, Execution: "live", Confirmed: true, Browser: &experiment.BrowserConfig{Browser: "manual", Mode: "DIRECT", Interface: "any", Listen: "127.0.0.1:18080", Authorized: true}}
				if row["ManualTargetRequired"] == true {
					c.Browser.URL = "https://example.test/"
				}
				if id <= 5 {
					c.Browser.DecoySNI = "xxxxxxx.xxxx"
				}
				c.Browser.ObservationOnly = passive
				if err := validateBrowserRequest(c); err != nil {
					t.Fatalf("v%d: %v", variant, err)
				}
				if check, err := experiment.Validate(c); err != nil || !check.Available {
					t.Fatalf("v%d: %v %v", variant, check, err)
				}
				if passive {
					c.Browser.URL = ""
					if validateBrowserRequest(c) == nil {
						t.Fatal("accepted unscoped observation")
					}
				}
			}
		})
	}
}

func TestBrowserNeverPinsPrivateDNSForPublicHost(t *testing.T) {
	c := experiment.Config{Method: 13, Browser: &experiment.BrowserConfig{URL: "https://public.example/"}}
	private := net.IPAddr{IP: net.ParseIP("10.10.34.35")}
	public := net.IPAddr{IP: net.ParseIP("192.0.2.9")}
	if ip, err := browserDestinationIP(c, []net.IPAddr{private, public}); err != nil || ip != "192.0.2.9" {
		t.Errorf("mixed DNS pinned %q, %v", ip, err)
	}
	if ip, err := browserDestinationIP(c, []net.IPAddr{private}); err == nil || ip != "" || !strings.Contains(err.Error(), "10.10.34.35") {
		t.Errorf("private DNS result = %q, %v", ip, err)
	}
	for _, host := range []string{"localhost", "owned.test", "10.10.34.35"} {
		c.Browser.URL = "https://" + host + "/"
		if _, err := browserDestinationIP(c, []net.IPAddr{private}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBrowserFailureBeforeCaptureHasReasonAndClosedStages(t *testing.T) {
	r := &experiment.Result{Live: &experiment.LiveExecution{Pipeline: []experiment.PipelineStage{{Name: "CAPTURE", State: "PENDING"}, {Name: "EXECUTE", State: "PENDING"}}}}
	finishBrowserResult(context.Background(), r, fmt.Errorf("no usable IPv4"))
	if r.Live.Pipeline[0].State != "BLOCKED" || r.Assessment.Outcome == "" || !strings.Contains(r.Assessment.Detail, "no usable IPv4") || r.Live.Pipeline[1].Ended.Before(time.Unix(1, 0)) {
		t.Fatalf("lost preflight failure: %+v", r)
	}
}

func TestBrowserBlockedPreflightClosesAllStagesAndPersistsReason(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := experiment.Config{Method: 13, Execution: "live", Trials: 1, Browser: &experiment.BrowserConfig{URL: "https://owned.test/page?private=value", Browser: "manual", Mode: "DIRECT", Interface: "any", ObservationOnly: true}}
	r, err := s.runBrowserExperiment(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Execution != "LIVE_BLOCKED" || r.Classification != "MISSING REQUIREMENTS" || r.Assessment.Detail == "" || r.Live.Target != "https://owned.test/page" || r.Live.NetworkMode != "DIRECT" || r.Live.Outcome.Executed != "NOT_EXECUTED" {
		t.Fatalf("incomplete blocked report: %#v %#v", r.Assessment, r.Live)
	}
	if len(r.Live.Pipeline) != 8 {
		t.Fatal("missing pipeline")
	}
	for _, stage := range r.Live.Pipeline {
		if stage.State != "BLOCKED" || stage.Ended.IsZero() {
			t.Fatalf("unfinished preflight: %#v", stage)
		}
	}
	raw, err := s.Store.Get("experiment", r.ID)
	if err != nil || strings.Contains(string(raw), "private=value") || strings.Contains(string(raw), "PENDING") {
		t.Fatalf("invalid persisted report: %v", err)
	}
}

func TestBrowserStopAndSaveIsIdempotent(t *testing.T) {
	for _, canFinish := range []bool{true, false} {
		t.Run(fmt.Sprint(canFinish), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p := &manualProxySession{state: "RUNNING", finish: make(chan struct{}), done: make(chan struct{}), canFinish: canFinish, cancel: cancel}
			s := &Server{manualProxy: p}
			stopped := make(chan error, 4)
			for range 4 {
				go func() {
					wait, stop := context.WithTimeout(context.Background(), 2*time.Second)
					defer stop()
					_, err := s.finishManualProxyContext(wait, true)
					stopped <- err
				}()
			}
			select {
			case <-p.finish:
				if !canFinish {
					t.Error("no eligible traffic yet")
				}
			case <-ctx.Done():
				if canFinish {
					t.Error("cancelled a session ready for analysis")
				}
			case <-time.After(time.Second):
				t.Error("stop signal never arrived")
			}
			if p.snapshot()["State"] != "STOPPING" {
				t.Error("wrong state during drain")
			}
			p.mu.Lock()
			p.state = "STOPPED"
			p.mu.Unlock()
			close(p.done)
			for range 4 {
				if err := <-stopped; err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestBrowserObservationSessionScope(t *testing.T) {
	c := experiment.Config{Method: 13, Variant: 0, Browser: &experiment.BrowserConfig{Browser: "manual", Mode: "DIRECT", Interface: "any", URL: "https://owned.test/one?private=secret", ObservationOnly: true}}
	if view := describeManualSelection(c); view.Target != "https://owned.test/one" || view.Method != 13 || !view.ObservationOnly || view.Baseline {
		t.Fatal(view)
	}
	conn := browserConnection{Target: "owned.test:443", OutboundLocal: "127.0.0.1:12345", OutboundRemote: "127.0.0.1:443"}
	key := browserPathKey(c.Browser, conn)
	conn.OutboundLocal = "127.0.0.1:54321"
	conn.Target = "OWNED.TEST:443"
	c.Browser.URL = "https://owned.test/two"
	if key != browserPathKey(c.Browser, conn) {
		t.Error("ephemeral port or URL path broke grouping")
	}
	for _, change := range []func(*experiment.BrowserConfig, *browserConnection){
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.Browser = "chromium" },
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.Mode = "VPN_PROXY" },
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.VPNSession = "changed" },
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.Provider = "changed" },
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.Interface = "changed" },
		func(b *experiment.BrowserConfig, _ *browserConnection) { b.Proxy = "http://127.0.0.1:9876" },
		func(_ *experiment.BrowserConfig, h *browserConnection) { h.OutboundLocal = "192.0.2.88:54321" },
		func(_ *experiment.BrowserConfig, h *browserConnection) { h.OutboundRemote = "192.0.2.44:443" },
		func(_ *experiment.BrowserConfig, h *browserConnection) { h.Target = "other.test:443" },
	} {
		b, h := *c.Browser, conn
		change(&b, &h)
		if browserPathKey(&b, h) == key {
			t.Errorf("different observation grouped: %#v %v", b, h)
		}
	}
}
