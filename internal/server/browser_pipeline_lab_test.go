package server

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestBrowserEightStageOwnedLocalLaboratory(t *testing.T) {
	if os.Getenv("MEDODPI_BROWSER_PIPELINE_LAB") != "1" {
		t.Skip("requires explicit normal-user browser/capture laboratory; no VPN or public endpoints")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		w.Header().Set("X-Medo-Run-ID", r.URL.Query().Get("__medodpi_run"))
		w.Header().Set("X-Medo-Peer-IP", host)
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, "<!doctype html><title>Owned pipeline endpoint</title><p>Actual browser request</p>")
	}))
	defer server.Close()
	pin := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	root, err := os.MkdirTemp("", "medodpi-browser-pipeline-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Evidence directory:", root)
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		name            string
		method, variant int
		mode, scheme    string
	}{
		{"method7-direct", 7, 2, "DIRECT", ""},
		{"method37-direct", 37, 1, "DIRECT", ""},
		{"method38-direct", 38, 1, "DIRECT", ""},
		{"method39-direct", 39, 0, "DIRECT", ""},
		{"method6-identical-overlap", 6, 1, "DIRECT", ""},
		{"method9-out-of-window", 9, 0, "DIRECT", ""},
		{"method10-checksum-rst", 10, 0, "DIRECT", ""},
		{"method14-receiver-syn-load", 14, 0, "DIRECT", ""},
		{"method15-receiver-bad-ack", 15, 0, "DIRECT", ""},
		{"method15-receiver-control", 15, 1, "DIRECT", ""},
		{"method16-receiver-bad-ack-load", 16, 0, "DIRECT", ""},
		{"method17-receiver-small-window", 17, 0, "DIRECT", ""},
		{"method18-receiver-triple-load", 18, 0, "DIRECT", ""},
		{"method19-receiver-null-flags", 19, 0, "DIRECT", ""},
		{"method23-receiver-nine-resets", 23, 0, "DIRECT", ""},
		{"method20-fingerprint", 20, 0, "DIRECT", ""},
		{"method47-reordered-splits", 47, 2, "DIRECT", ""},
		{"method48-fragments", 48, 1, "DIRECT", ""},
		{"method55-ordinary-pointer", 55, 1, "DIRECT", ""},
		{"method56-ordinary-syn", 56, 0, "DIRECT", ""},
		{"method57-small-mss", 57, 4, "DIRECT", ""},
		{"method51-record-control", 51, 0, "DIRECT", ""},
		{"method52-handshake-fragments", 52, 7, "DIRECT", ""},
		{"method53-sni-control", 53, 0, "DIRECT", ""},
		{"method37-http-chain", 37, 1, "VPN_PROXY", "http"},
		{"method7-socks-chain", 7, 4, "VPN_PROXY", "socks5"},
		{"method37-http-error", 37, 1, "DIRECT", ""},
		{"method37-cancel", 37, 1, "DIRECT", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := experiment.Config{Method: 37, Variant: 1, Trials: 1, Execution: "live", Confirmed: true, TimeoutMS: 30000, Browser: &experiment.BrowserConfig{Browser: "chromium", URL: server.URL, Mode: "DIRECT", Interface: "any", Authorized: true, Headless: true, CertificateSPKI: base64.StdEncoding.EncodeToString(pin[:])}}
			c.Method, c.Variant, c.Browser.Mode = tc.method, tc.variant, tc.mode
			if tc.method == 39 {
				// A hostname makes Chromium supply the visible SNI that method39
				// fragments. The certificate SPKI remains pinned to this endpoint.
				c.Browser.URL = strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
			}
			if tc.name == "method37-http-error" {
				c.Browser.URL += "/error"
			}
			if tc.name == "method37-cancel" {
				c.Browser.URL += "/slow"
			}
			if tc.scheme != "" {
				upstream := ownedPipelineProxy(t, tc.scheme, strings.TrimPrefix(server.URL, "https://"))
				c.Browser.Proxy = tc.scheme + "://" + upstream
				c.Browser.Provider = "OWNED_LOCAL_TEST_PROXY_NOT_A_VPN"
				c.Browser.Interface = "lo"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if tc.name == "method37-cancel" {
				stopped := make(chan struct{})
				go func() {
					defer close(stopped)
					for {
						if ctx.Err() != nil {
							return
						}
						s.Experiments.Mu.Lock()
						stage := s.Experiments.Stage
						s.Experiments.Mu.Unlock()
						if stage == "CAPTURE RESULTS RUNNING" {
							s.Experiments.Cancel()
							return
						}
						time.Sleep(10 * time.Millisecond)
					}
				}()
				defer func() { cancel(); <-stopped }()
			}
			r, err := s.runExperiment(ctx, c)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.MarshalIndent(r, "", "  ")
			_ = os.WriteFile(filepath.Join(root, tc.name+".json"), raw, 0600)
			if tc.name == "method37-cancel" {
				if r.Live == nil || r.Live.Status != "CANCELLED" || s.Capture.Status().State == "capturing" || len(r.Live.Captures) != 2 {
					t.Fatalf("STOP did not retain capture and release resources: %s", raw)
				}
				for _, stage := range r.Live.Pipeline {
					if stage.State == "RUNNING" || stage.State == "PENDING" {
						t.Fatal("unfinished stage after STOP", stage)
					}
				}
				if _, err = s.Store.Get("experiment", r.ID); err != nil {
					t.Fatal(err)
				}
				return
			}
			if r.Live == nil || r.Live.Status != "COMPLETED" {
				t.Fatalf("pipeline failed: %s", raw)
			}
			for i, stage := range r.Live.Pipeline {
				if stage.Name != browserStages[i] || stage.State != "COMPLETED" {
					t.Fatalf("stage incomplete: %+v", stage)
				}
			}
			validated := "METHOD_OPERATION_OBSERVED"
			if experiment.BrowserTCPReceiverMethod(tc.method) {
				validated = "RECEIVER_METHOD_OPERATION_OBSERVED"
			}
			if len(r.Live.Captures) != 2 || r.Live.Outcome.Validated != validated {
				t.Fatal("actual pipeline evidence missing")
			}
			if experiment.BrowserTCPReceiverMethod(tc.method) {
				if path := r.Live.NetworkPath.(browserPath); path.TrafficLayer != "BROWSER_TCP_LOCAL_RECEIVE_PATH" {
					t.Fatal("receiver traffic layer mislabeled", path.TrafficLayer)
				}
				if r.Live.Outcome.Transmitted != "LOCAL_RECEIVER_VERDICT_VERIFIED; REMOTE_TRANSMISSION_NOT_INFERRED" {
					t.Fatal("local receiver operation mislabeled as wire transmission", r.Live.Outcome)
				}
				rawPlan, _ := json.Marshal(r.Live.Plan)
				var plan struct {
					Connections []experiment.BrowserTCPAdapterReport
				}
				if err := json.Unmarshal(rawPlan, &plan); err != nil || len(plan.Connections) == 0 {
					t.Fatal("missing receiver operation report", err)
				}
				resets := 0
				for _, report := range plan.Connections {
					if report.InboundVerdictsApplied != 1 || report.PacketsTransmitted != 0 || len(report.Errors) != 0 {
						t.Fatalf("invalid local receiver evidence: %+v", report)
					}
					resets += report.ReceiverResetsObserved
				}
				t.Logf("receiver operations=%d outbound resets=%d page=%t", len(plan.Connections), resets, r.Assessment.ApplicationSucceeded)
			}
			if r.Assessment.ApplicationSucceeded != (tc.name != "method37-http-error") {
				t.Fatalf("browser document did not load: %s", raw)
			}
			if tc.mode == "VPN_PROXY" {
				path := r.Live.NetworkPath.(browserPath)
				if !strings.HasPrefix(path.VPNPath, "NOT_VERIFIED") || !path.MethodBytesCaptured || !path.UpstreamConnected {
					t.Fatal("local proxy misrepresented as verified VPN", path)
				}
			}
			if r.Live.Outcome.ProtocolDesynchronization != "NOT_MEASURED" {
				t.Fatal("unmeasured DPI behavior claimed")
			}

		})
	}
}

// A real, endpoint-restricted local chain. This deliberately provides no VPN
// transport or egress proof and must never be labeled a VPN validation.
func ownedPipelineProxy(t *testing.T, scheme, target string) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			client, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer client.Close()
				_ = client.SetDeadline(time.Now().Add(25 * time.Second))
				reader := bufio.NewReader(client)
				if scheme == "http" {
					req, e := http.ReadRequest(reader)
					if e != nil || req.Method != "CONNECT" || req.Host != target {
						return
					}
				} else {
					header := make([]byte, 2)
					if _, e := io.ReadFull(reader, header); e != nil || header[0] != 5 {
						return
					}
					methods := make([]byte, int(header[1]))
					if _, e := io.ReadFull(reader, methods); e != nil {
						return
					}
					_, _ = client.Write([]byte{5, 0})
					request := make([]byte, 4)
					if _, e := io.ReadFull(reader, request); e != nil || request[0] != 5 || request[1] != 1 {
						return
					}
					host := ""
					switch request[3] {
					case 1:
						b := make([]byte, 4)
						if _, e := io.ReadFull(reader, b); e != nil {
							return
						}
						host = net.IP(b).String()
					case 3:
						n, e := reader.ReadByte()
						if e != nil {
							return
						}
						b := make([]byte, int(n))
						if _, e = io.ReadFull(reader, b); e != nil {
							return
						}
						host = string(b)
					default:
						return
					}
					port := make([]byte, 2)
					if _, e := io.ReadFull(reader, port); e != nil {
						return
					}
					if net.JoinHostPort(host, fmt.Sprint(binary.BigEndian.Uint16(port))) != target {
						return
					}
				}
				upstream, e := net.DialTimeout("tcp", target, 2*time.Second)
				if e != nil {
					return
				}
				defer upstream.Close()
				if scheme == "http" {
					_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
				} else {
					_, _ = client.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				}
				copied := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, reader); _ = upstream.Close(); close(copied) }()
				_, _ = io.Copy(client, upstream)
				_ = client.Close()
				_ = upstream.Close()
				<-copied
			}()
		}
	}()
	t.Cleanup(func() { _ = listener.Close(); <-done })
	return listener.Addr().String()
}
