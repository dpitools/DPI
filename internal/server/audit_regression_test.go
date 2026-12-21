package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"medodpi/internal/capture"
	"medodpi/internal/experiment"
)

func TestCaptureUploadClearsPreviousExperimentContext(t *testing.T) {
	for _, channel := range []string{"primary", "inner", "outer"} {
		t.Run(channel, func(t *testing.T) {
			s, err := New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			engine := s.Capture
			if channel == "inner" {
				engine = s.Inner
			} else if channel == "outer" {
				engine = s.Outer
			}
			if err := engine.SetContext("live", "previous-run", "previous-vpn"); err != nil {
				t.Fatal(err)
			}
			frames, err := experiment.Baseline(experiment.Config{})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "fixture.pcap")
			if err := experiment.WriteCapture(path, frames); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			response := inventoryRequest(t, s, http.MethodPost, "/files/open?name=fixture.pcap&channel="+channel, data, true, nil)
			if response.Code != http.StatusOK {
				t.Fatalf("upload: %d %s", response.Code, response.Body.String())
			}
			status := engine.Status()
			if status.Channel != channel || status.CorrelationID != "" || status.VPNSessionID != "" {
				t.Fatalf("import attributed to previous experiment: %+v", status)
			}
			raw, err := s.Store.Get("capture", status.FileID)
			if err != nil {
				t.Fatal(err)
			}
			var file capture.File
			if err := json.Unmarshal(raw, &file); err != nil {
				t.Fatal(err)
			}
			if file.Channel != channel || file.CorrelationID != "" || file.VPNSessionID != "" {
				t.Fatalf("saved import attributed to previous experiment: %+v", file)
			}
			if err := engine.SetContext("live", "saved-run", "saved-vpn"); err != nil {
				t.Fatal(err)
			}
			response = inventoryRequest(t, s, http.MethodPost, "/files/open?name=invalid.pcap&channel="+channel, []byte("invalid"), true, nil)
			status = engine.Status()
			if response.Code != http.StatusBadRequest || status.Channel != "live" || status.CorrelationID != "saved-run" || status.VPNSessionID != "saved-vpn" {
				t.Fatalf("failed import changed the previous context: status=%+v response=%d", status, response.Code)
			}
		})
	}
}

func TestRestoredCaptureAcceptsDotPrefixedDirectoryWithinDataRoot(t *testing.T) {
	root := t.TempDir()
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "..captures", "fixture.pcap")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("capture data"), 0600); err != nil {
		s.Close()
		t.Fatal(err)
	}
	file := capture.File{ID: "dot-prefixed-capture", Path: path, Name: "fixture.pcap", Channel: "primary"}
	if err := s.Store.Put("capture", file.ID, file); err != nil {
		s.Close()
		t.Fatal(err)
	}
	s.Close()
	s, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, found := s.Capture.File(file.ID); !found {
		t.Fatal("valid capture under ..captures disappeared after restart")
	}
}

func TestBrowserHTTPProxyRelaysFinalResponseAfterEarlyHints(t *testing.T) {
	endpoint, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := endpoint.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, err = http.ReadRequest(bufio.NewReader(conn))
		if err == nil {
			_, err = io.WriteString(conn, "HTTP/1.1 103 Early Hints\r\nLink: </style.css>; rel=preload\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 13\r\nConnection: close\r\n\r\nfinal content")
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ready := make(chan struct{})
	target := "http://" + endpoint.Addr().String()
	b := &browserRun{ctx: ctx, directIP: "127.0.0.1", methodStarted: true, processingOK: true, processingReady: ready,
		s: &Server{Experiments: &experiment.Manager{}},
		c: experiment.Config{Method: 24, Variant: 1, Browser: &experiment.BrowserConfig{URL: target, Mode: "DIRECT"}},
		r: &experiment.Result{Live: &experiment.LiveExecution{}},
	}
	b.processingOnce.Do(func() { close(ready) })
	proxy := httptest.NewServer(http.HandlerFunc(b.handleCONNECT))
	defer proxy.Close()
	defer func() { b.cancelTunnels(); b.workers.Wait() }()
	proxyURL, _ := url.Parse(proxy.URL)
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get(target + "/")
	if err != nil {
		t.Fatalf("final response lost after 103 Early Hints: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || !bytes.Equal(body, []byte("final content")) {
		t.Fatalf("final response corrupted: status=%d body=%q error=%v", response.StatusCode, body, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestBrowserHTTPResponseRejectsTooManyInformationalResponses(t *testing.T) {
	var stream bytes.Buffer
	for i := 0; i < 33; i++ {
		fmt.Fprint(&stream, "HTTP/1.1 103 Early Hints\r\n\r\n")
	}
	fmt.Fprint(&stream, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n")
	_, err := readBrowserHTTPResponse(&stream, &http.Request{Method: http.MethodGet})
	if err == nil {
		t.Fatal("unbounded informational response sequence accepted")
	}
}

func TestManualProxyPreflightDNSHonorsRequestCancellation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser execution requires Linux")
	}
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var releaseOnce sync.Once
	releaseResolver := func() { releaseOnce.Do(func() { close(release) }) }
	resolver := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		once.Do(func() { close(started) })
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, fmt.Errorf("test resolver released")
		}
	}}
	defer func() { releaseResolver(); net.DefaultResolver = resolver }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/v1/live/browser/proxy/start", strings.NewReader(`{"Method":39,"Trials":1,"Execution":"live","Confirmed":true,"Browser":{"Browser":"manual","Listen":"127.0.0.1:18080","URL":"https://slow-preflight.example.","Mode":"VPN_TUN","Interface":"medodpi-test-tun","Authorized":true}}`)).WithContext(ctx)
	request.Header.Set("X-Medo-Token", s.Token)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); s.Handler().ServeHTTP(response, request) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("preflight never reached DNS")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		// Release the resolver before failing so an old uncancellable preflight
		// cannot keep Server.Close waiting for this request's lock.
		releaseResolver()
		<-done
		t.Fatal("cancelled browser preflight kept waiting for DNS")
	}
}

func TestBlockedBrowserPreflightStorageHonorsCancellation(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	connection, err := s.Store.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.runBrowserExperiment(ctx, experiment.Config{Method: 13, Browser: &experiment.BrowserConfig{}})
		done <- err
	}()
	deadline := time.After(time.Second)
	for s.Store.DB.Stats().WaitCount == 0 {
		select {
		case <-deadline:
			t.Fatal("browser preflight never reached blocked storage")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled preflight returned %v", err)
		}
	case <-time.After(time.Second):
		connection.Close()
		<-done
		t.Fatal("cancelled browser preflight kept waiting for storage")
	}
}
