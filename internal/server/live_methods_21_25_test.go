//go:build linux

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
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestLiveAllVariantsMethods21To25OverWlp8s0(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_21_25") != "1" {
		t.Skip("opt-in live wlp8s0 test suite for Methods 21-25")
	}
	httpsURL := os.Getenv("MEDODPI_LIVE_HTTPS_TARGET")
	if httpsURL == "" {
		httpsURL = "https://www.youtube.com/"
	}
	httpsHost := "www.youtube.com"
	httpURL := os.Getenv("MEDODPI_LIVE_HTTP_TARGET")
	if httpURL == "" {
		httpURL = "http://example.com/"
	}
	httpHost := "example.com"
	if u, err := url.Parse(httpURL); err == nil && u.Hostname() != "" {
		httpHost = u.Hostname()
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
	port := 18500
	for _, row := range methods {
		id := row["ID"].(int)
		if id < 21 || id > 25 {
			continue
		}
		variants := row["BrowserVariants"].([]int)
		scheme := row["BrowserScheme"].(string)
		for _, v := range variants {
			port++
			myPort := port
			name := fmt.Sprintf("M%02d_V%d", id, v)
			t.Run(name, func(t *testing.T) {
				listen := fmt.Sprintf("127.0.0.1:%d", myPort)
				targetURL := httpsURL
				if scheme == "http" {
					targetURL = httpURL
				}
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
						URL:               targetURL,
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

				protoResult := ""
				if scheme == "http" {
					conn, dialErr := net.DialTimeout("tcp4", listen, 3*time.Second)
					if dialErr != nil {
						t.Fatalf("dial local proxy: %v", dialErr)
					}
					_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
					_, _ = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: MedoDPI-LiveTest/1.0\r\nConnection: close\r\n\r\n", httpURL, httpHost)
					reader := bufio.NewReader(conn)
					resp, respErr := http.ReadResponse(reader, &http.Request{Method: "GET"})
					if respErr != nil {
						protoResult = fmt.Sprintf("http_err=%v", respErr)
					} else {
						body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
						_ = resp.Body.Close()
						protoResult = fmt.Sprintf("HTTP_%d(%dB)", resp.StatusCode, len(body))
					}
					_ = conn.Close()
				} else {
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
					if hsErr != nil {
						protoResult = fmt.Sprintf("tls_err=%v", hsErr)
					} else {
						protoResult = fmt.Sprintf("TLS_OK(%s)", tls.VersionName(tlsConn.ConnectionState().Version))
					}
					_ = tlsConn.Close()
				}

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

				// Dump wire packets for representative variants or any failure.
				dumpWire := finalStatus.State == "FAILED" || outcome == "FAILED" || validated == "" || validated == "NOT_VALIDATED" ||
					(id == 21 && (v == 0 || v == 1 || v == 3)) ||
					(id == 22 && (v == 0 || v == 8 || v == 10)) ||
					(id == 23) || (id == 24) || (id == 25)
				if dumpWire {
					rows, count, _ := s.Capture.Packets("", 0, 0, 40)
					t.Logf("[%s] Capture total=%d:", name, count)
					for _, p := range rows {
						if p.Source == "127.0.0.1" && p.Destination == "127.0.0.1" {
							continue
						}
						t.Logf("  #%02d %s:%d -> %s:%d flags=%-4s seq=%-10d ack=%-10d win=%-5d len=%-4d pay=%-4d ttl=%-3d csum=%s",
							p.Number, p.Source, p.SrcPort, p.Destination, p.DstPort, p.Flags, p.Seq, p.Ack, p.Window, p.Length, p.PayloadLength, p.TTL, p.Checksum)
					}
				}

				if id == 23 {
					rows, _, _ := s.Capture.Packets("", 0, 0, 200)
					clientRSTs := 0
					for _, p := range rows {
						if p.Source != "127.0.0.1" && p.DstPort == 443 && p.Flags == "R" {
							clientRSTs++
						}
					}
					if clientRSTs < 9 {
						t.Errorf("[%s] expected at least 9 client-induced outbound RST packets on %s, got %d", name, outboundIface, clientRSTs)
					}
				}
				if finalStatus.State == "FAILED" || outcome == "FAILED" || validated == "" || validated == "NOT_VALIDATED" {
					t.Errorf("[%s] FAILED or NOT_VALIDATED: state=%s outcome=%s validated=%q err=%q liveErrs=%v",
						name, finalStatus.State, outcome, validated, finalStatus.Error, liveErrs)
				}
			})
		}
	}
}
