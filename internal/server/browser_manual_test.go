package server

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestManualProxyPreflightDoesNotNeedInstalledBrowser(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("manual browser execution requires Linux")
	}
	c := experiment.Config{Method: 39, Trials: 1, Execution: "live", TimeoutMS: 300000, Confirmed: true, Browser: &experiment.BrowserConfig{Browser: "manual", Listen: "127.0.0.1:18080", Mode: "DIRECT", Interface: "any", Authorized: true}}
	if err := validateBrowserRequest(c); err != nil {
		t.Fatal(err)
	}
	if check, err := experiment.Validate(c); err != nil || !check.Available {
		t.Fatalf("manual preflight: %+v %v", check, err)
	}
	for _, change := range []func(*experiment.Config){
		func(c *experiment.Config) { c.Browser.Listen = "0.0.0.0:18080" },
		func(c *experiment.Config) { c.Browser.Listen = "localhost:18080" },
		func(c *experiment.Config) { c.Browser.Listen = "127.0.0.1:0" },
		func(c *experiment.Config) { c.Browser.Listen = "127.0.0.1:65536" },
		func(c *experiment.Config) { c.Browser.Authorized = false },
		func(c *experiment.Config) { c.Method = 13 },
		func(c *experiment.Config) { c.Browser.Baseline = true },
		func(c *experiment.Config) {
			c.Browser.Mode, c.Browser.Proxy, c.Browser.Provider, c.Browser.Interface = "VPN_PROXY", "http://127.0.0.1:18080", "external", "lo"
		},
	} {
		v := c
		browser := *c.Browser
		v.Browser = &browser
		change(&v)
		if err := validateBrowserRequest(v); err == nil {
			t.Fatalf("invalid manual request accepted: %+v", v.Browser)
		}
	}
	c.Method, c.Variant, c.Browser.Baseline = 37, 2, true
	if err := validateBrowserRequest(c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, outbound, want string }{{"VPN_TUN", "tun0", "any"}, {"VPN_PROXY", "lo", "lo"}, {"DIRECT", "any", "any"}} {
		if got := browserCaptureInterface(&experiment.BrowserConfig{Mode: tc.mode, Interface: tc.outbound}); got != tc.want {
			t.Fatalf("capture for %s = %s, missing a proxy leg", tc.mode, got)
		}
	}
}

func TestManualProxyObservationPublishesReadyAndStopsWithoutPageClaim(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &manualProxySession{ready: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
	ctx = context.WithValue(ctx, manualProxyKey{}, p)
	b := browserRun{ctx: ctx, s: &Server{Experiments: &experiment.Manager{}}, r: &experiment.Result{ID: "local-test", Live: &experiment.LiveExecution{}}, path: browserPath{BrowserSession: "manual-test"}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		result, err := b.observeManualProxy(ctx, "127.0.0.1:18080")
		if err != nil || result.MainDocumentLoaded || result.PageLoadCompleted || result.Browser != "manual" {
			t.Errorf("manual page measurement invented: %+v %v", result, err)
		}
	}()
	select {
	case <-p.ready:
	case <-time.After(time.Second):
		t.Fatal("proxy readiness not published")
	}
	status := p.snapshot()
	if status["Proxy"] != "http://127.0.0.1:18080" || status["RunID"] != "local-test" || status["State"] != "RUNNING" {
		t.Fatal(status)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("manual session ignored STOP")
	}
}

func TestEmergencyStopCancelsManualProxyBeforeExperimentStarts(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &manualProxySession{state: "STARTING", cancel: cancel, done: make(chan struct{})}
	close(p.done)
	s.manualProxy = p
	request := httptest.NewRequest("POST", "/api/v1/experiments/cancel", nil)
	request.Host = "localhost"
	request.Header.Set("X-Medo-Token", s.Token)
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	if response.Code != 200 || ctx.Err() != context.Canceled || !strings.Contains(response.Body.String(), `"State":"STARTING"`) {
		t.Fatalf("STOP missed starting proxy: %d %v", response.Code, ctx.Err())
	}
}

func TestManualProxyStopDuringPreflight(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("manual browser execution requires Linux")
	}
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Pause tunnel validation in a local resolver callback. No DNS packet,
	// listener, tunnel, or capture is needed for this test.
	lookup := make(chan struct{}, 1)
	release := make(chan struct{})
	previous := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		select {
		case lookup <- struct{}{}:
		default:
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, fmt.Errorf("test lookup ended")
		}
	}}
	defer func() {
		close(release)
		net.DefaultResolver = previous
	}()
	const route = "/api/v1/live/browser/proxy/"
	const config = `{"Method":13,"Trials":1,"Execution":"live","Confirmed":true,"Browser":{"Browser":"manual","Listen":"127.0.0.1:18080","Mode":"VPN_TUN","Interface":"test-tun","URL":"https://setup.example.test/?q=private","Authorized":true,"ObservationOnly":true}}`
	start := make(chan *httptest.ResponseRecorder, 1)
	go func() { start <- requestAPI(s, "POST", route+"start", config) }()
	select {
	case <-lookup:
	case response := <-start:
		t.Fatalf("preflight did not reach resolver: %s", response.Body.String())
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for resolver")
	}
	state := requestAPI(s, "GET", route+"status", "")
	if !strings.Contains(state.Body.String(), `"State":"STARTING"`) || strings.Contains(state.Body.String(), "private") {
		t.Errorf("unexpected startup status: %s", state.Body.String())
	}
	stop := requestAPI(s, "POST", route+"stop", "")
	if stop.Code != http.StatusOK || !strings.Contains(stop.Body.String(), `"State":"STOPPED"`) {
		t.Fatalf("stop missed pending preflight: %d %s", stop.Code, stop.Body.String())
	}
	select {
	case response := <-start:
		if response.Code != http.StatusOK || response.Body.String() != stop.Body.String() {
			t.Fatalf("start did not observe the same stop: %s", response.Body.String())
		}
	case <-time.After(time.Second):
		t.Fatal("start still pending after stop")
	}
	if s.Experiments.Running || s.Capture.Status().State == "capturing" {
		t.Fatal("stopped preflight started an experiment")
	}
}

// Real TLS over an owned CONNECT proxy exercises record composition for each
// connection. No capture, privileged networking, public website or VPN is used.
func TestManualProxyAppliesChainToEveryHTTPSConnection(t *testing.T) {
	for _, scheme := range []string{"http", "socks5"} {
		t.Run(scheme, func(t *testing.T) {
			endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "owned local TLS response") }))
			defer endpoint.Close()
			target := strings.TrimPrefix(endpoint.URL, "https://")
			upstream := ownedPipelineProxy(t, scheme, target)
			s, err := New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ready := make(chan struct{})
			targetHost, _, _ := net.SplitHostPort(target)
			b := &browserRun{ctx: ctx, s: s, directIP: targetHost, methodStarted: true, processingReady: ready, processingOK: true,
				c: experiment.Config{Method: 37, Variant: 2, Chain: []experiment.ChainStep{{Method: 39, Variant: 0}, {Method: 38, Variant: 1}}, Browser: &experiment.BrowserConfig{Browser: "manual", URL: endpoint.URL, Mode: "VPN_PROXY", Proxy: scheme + "://" + upstream}},
				r: &experiment.Result{Live: &experiment.LiveExecution{}},
			}
			b.processingOnce.Do(func() { close(ready) })
			proxy := httptest.NewServer(http.HandlerFunc(b.handleCONNECT))
			defer proxy.Close()
			defer func() { b.cancelTunnels(); b.workers.Wait() }()
			for i := 0; i < 3; i++ {
				conn, err := net.DialTimeout("tcp", strings.TrimPrefix(proxy.URL, "http://"), time.Second)
				if err != nil {
					t.Fatal(err)
				}
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				if _, err = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
					t.Fatal(err)
				}
				reader := bufio.NewReader(conn)
				response, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
				if err != nil || response.StatusCode != 200 {
					t.Fatalf("CONNECT: %v %v", response, err)
				}
				tlsConn := tls.Client(&bufferedTunnelConn{Conn: conn, reader: reader}, &tls.Config{InsecureSkipVerify: true, ServerName: "example.test"})
				if err = tlsConn.HandshakeContext(ctx); err != nil {
					t.Fatal(err)
				}
				_, err = fmt.Fprint(tlsConn, "GET / HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n\r\n")
				if err != nil {
					t.Fatal(err)
				}
				got, err := http.ReadResponse(bufio.NewReader(tlsConn), &http.Request{Method: "GET"})
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(got.Body)
				_ = got.Body.Close()
				_ = tlsConn.Close()
				if err != nil || string(body) != "owned local TLS response" {
					t.Fatalf("response lost: %q %v", body, err)
				}
			}
			b.cancelTunnels()
			b.workers.Wait()
			if len(b.path.Connections) != 3 || len(b.plans) != 3 || len(b.r.Live.Errors) > 0 {
				t.Fatalf("later connections skipped method: %+v %+v", b.path, b.r.Live.Errors)
			}
			for _, c := range b.path.Connections {
				if len(c.ChainSteps) != 2 || c.InputSHA256 == c.CandidateSHA256 || c.ChainSteps[1].OutputSHA256 != c.CandidateSHA256 {
					t.Fatalf("chain not applied: %+v", c)
				}
			}
		})
	}
}

func TestManualProxyAPIRejectsUnscopedStartBeforeOpeningListener(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, payload := range []string{
		`{"Method":39,"Trials":1,"Execution":"live","Confirmed":true,"Browser":{"Browser":"manual","Listen":"0.0.0.0:18080","Mode":"DIRECT","Interface":"any","Authorized":true}}`,
		`{"Method":13,"Trials":1,"Execution":"live","Confirmed":true,"Browser":{"Browser":"manual","Listen":"127.0.0.1:18080","Mode":"DIRECT","Interface":"any","Authorized":true}}`,
	} {
		request := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/start", strings.NewReader(payload))
		request.Host = "localhost"
		request.Header.Set("X-Medo-Token", s.Token)
		response := httptest.NewRecorder()
		s.Handler().ServeHTTP(response, request)
		if response.Code != 400 || s.manualProxy != nil {
			t.Fatalf("invalid manual proxy opened: %d %s", response.Code, response.Body.String())
		}
	}
	request := httptest.NewRequest("GET", "/api/v1/live/browser/proxy/status", nil)
	request.Host = "localhost"
	request.Header.Set("X-Medo-Token", s.Token)
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	var status map[string]any
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &status) != nil || status["State"] != "IDLE" {
		t.Fatal(response.Body.String())
	}
}
