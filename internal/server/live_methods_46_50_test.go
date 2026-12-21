//go:build linux

package server

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestMethods46To50Offline(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for _, m := range experiment.Methods() {
		if m.ID < 46 || m.ID > 50 {
			continue
		}
		for v, vname := range m.Variants {
			name := fmt.Sprintf("M%02d_V%d_offline", m.ID, v)
			t.Run(name, func(t *testing.T) {
				cfg := experiment.Config{
					Method:    m.ID,
					Variant:   v,
					Trials:    1,
					TimeoutMS: 5000,
					Execution: "offline",
					Confirmed: true,
				}
				res, err := s.runExperiment(context.Background(), cfg)
				if err != nil {
					t.Fatalf("M%02d V%d (%s) [offline] error: %v", m.ID, v, vname, err)
				}
				if res.Outcome == "FAILED" {
					t.Errorf("M%02d V%d (%s) [offline] outcome=FAILED", m.ID, v, vname)
				}
				t.Logf("M%02d V%d (%s) [offline]: outcome=%s", m.ID, v, vname, res.Outcome)
			})
		}
	}
}

func TestLiveAllVariantsMethods46To50OverWlp8s0(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_46_50") != "1" {
		t.Skip("opt-in live wlp8s0 test suite for Methods 46-50")
	}
	httpsURL := os.Getenv("MEDODPI_LIVE_HTTPS_TARGET")
	if httpsURL == "" {
		httpsURL = "https://example.com/"
	}
	httpsHost := "example.com"
	if u, err := url.Parse(httpsURL); err == nil && u.Hostname() != "" {
		httpsHost = u.Hostname()
	}
	outboundIface := os.Getenv("MEDODPI_LIVE_IFACE")
	if outboundIface == "" {
		outboundIface = "wlp8s0"
	}

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	caps := browserCapabilities()
	methods := caps["Methods"].([]map[string]any)
	port := 18900
	for _, row := range methods {
		id := row["ID"].(int)
		if id < 46 || id > 50 {
			continue
		}
		variants := row["BrowserVariants"].([]int)
		manual := row["ManualCompatible"].(bool)
		t.Logf("Method %d: BrowserVariants=%v BrowserTransport=%v ManualCompatible=%v DiagnosticVariants=%v",
			id, variants, row["BrowserTransport"], manual, row["DiagnosticVariants"])
		if !manual {
			continue
		}
		for _, v := range variants {
			port++
			myPort := port
			name := fmt.Sprintf("M%02d_V%d", id, v)
			t.Run(name, func(t *testing.T) {
				listen := fmt.Sprintf("127.0.0.1:%d", myPort)
				cfg := experiment.Config{
					Method:    id,
					Variant:   v,
					Trials:    1,
					TimeoutMS: 25000,
					Execution: "live",
					Confirmed: true,
					Browser: &experiment.BrowserConfig{
						Browser:           "manual",
						Listen:            listen,
						URL:               httpsURL,
						Mode:              "DIRECT",
						Interface:         "any",
						OutboundInterface: outboundIface,
						DOHURL:            "auto",
						Authorized:        true,
					},
				}
				payload, _ := json.Marshal(cfg)
				startReq := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/start", strings.NewReader(string(payload)))
				startReq.Host = "localhost"
				startReq.Header.Set("X-Medo-Token", s.Token)
				startResp := httptest.NewRecorder()
				s.Handler().ServeHTTP(startResp, startReq)
				if startResp.Code != 200 {
					t.Fatalf("proxy/start HTTP %d: %s", startResp.Code, startResp.Body.String())
				}

				conn, dialErr := net.DialTimeout("tcp4", listen, 3*time.Second)
				if dialErr != nil {
					t.Fatalf("dial local proxy: %v", dialErr)
				}
				_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
				_, _ = fmt.Fprintf(conn, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", httpsHost, httpsHost)
				reader := bufio.NewReader(conn)
				resp, respErr := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
				if respErr != nil || resp.StatusCode != 200 {
					_ = conn.Close()
					t.Fatalf("CONNECT failed: err=%v resp=%+v", respErr, resp)
				}
				tlsConn := tls.Client(&bufferedTunnelConn{Conn: conn, reader: reader}, &tls.Config{
					ServerName: httpsHost,
					MinVersion: tls.VersionTLS12,
				})
				hsCtx, hsCancel := context.WithTimeout(context.Background(), 6*time.Second)
				hsErr := tlsConn.HandshakeContext(hsCtx)
				hsCancel()
				protoResult := ""
				if hsErr != nil {
					protoResult = fmt.Sprintf("tls_err=%v", hsErr)
				} else {
					protoResult = fmt.Sprintf("TLS_OK(%s)", tls.VersionName(tlsConn.ConnectionState().Version))
				}
				_ = tlsConn.Close()

				time.Sleep(350 * time.Millisecond)
				stopReq := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/stop", nil)
				stopReq.Host = "localhost"
				stopReq.Header.Set("X-Medo-Token", s.Token)
				stopResp := httptest.NewRecorder()
				s.Handler().ServeHTTP(stopResp, stopReq)

				var finalStatus struct {
					State  string
					Error  string
					Result *experiment.Result
				}
				_ = json.Unmarshal(stopResp.Body.Bytes(), &finalStatus)
				outcome, validated, transmitted := "", "", ""
				var liveErrs []string
				if finalStatus.Result != nil {
					outcome = finalStatus.Result.Outcome
					if finalStatus.Result.Live != nil {
						validated = finalStatus.Result.Live.Outcome.Validated
						transmitted = finalStatus.Result.Live.Outcome.Transmitted
						liveErrs = finalStatus.Result.Live.Errors
					}
				}
				t.Logf("[%s] state=%s outcome=%s validated=%q transmitted=%q proto=%s err=%q liveErrs=%v",
					name, finalStatus.State, outcome, validated, transmitted, protoResult, finalStatus.Error, liveErrs)
				if finalStatus.State == "FAILED" && finalStatus.Result != nil && finalStatus.Result.Live != nil {
					b, _ := json.MarshalIndent(finalStatus.Result.Live.Plans, "", "  ")
					t.Logf("[%s] Plans=%s", name, string(b))
				}
				if finalStatus.State == "FAILED" || outcome == "FAILED" || validated == "" || validated == "NOT_VALIDATED" {
					t.Errorf("[%s] failed validation: state=%s outcome=%s validated=%q err=%q liveErrs=%v",
						name, finalStatus.State, outcome, validated, finalStatus.Error, liveErrs)
				}
			})
		}
	}
}
