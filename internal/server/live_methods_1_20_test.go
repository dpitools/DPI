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
	"os"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
	"medodpi/internal/packet"
)

func TestLiveMethods1To20OverWlp8s0(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_WLP8S0") != "1" {
		t.Skip("opt-in live wlp8s0 test suite")
	}
	targetURL := os.Getenv("MEDODPI_LIVE_TARGET")
	if targetURL == "" {
		targetURL = "https://www.youtube.com/"
	}
	targetHost := "www.youtube.com"
	decoySNI := "www.example.org"
	if strings.Contains(targetURL, "example.com") {
		targetHost = "example.com"
		decoySNI = "example.org"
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

	// Check Auto-DoH resolution over wlp8s0 first.
	ips, err := lookupBrowserIPv4WithOptions(context.Background(), targetHost, "auto", outboundIface)
	if err != nil {
		t.Fatalf("Auto DoH lookup for %s over %s failed: %v", targetHost, outboundIface, err)
	}
	t.Logf("Auto DoH resolved %s over %s -> %v", targetHost, outboundIface, browserIPv4Addresses(ips, true))

	type methodCase struct {
		method          int
		variant         int
		observationOnly bool
		oversizedHello  bool
	}
	cases := []methodCase{
		{method: 1, variant: 0, oversizedHello: true},
		{method: 2, variant: 0, oversizedHello: true},
		{method: 2, variant: 2, oversizedHello: true},
		{method: 3, variant: 0, oversizedHello: true},
		{method: 4, variant: 0, oversizedHello: true},
		{method: 5, variant: 0, oversizedHello: true},
		{method: 6, variant: 0, oversizedHello: true},
		{method: 6, variant: 1, oversizedHello: true},
		{method: 6, variant: 3, oversizedHello: true},
		{method: 7, variant: 2, oversizedHello: false},
		{method: 8, variant: 0, oversizedHello: false},
		{method: 9, variant: 0, oversizedHello: true},
		{method: 10, variant: 0, oversizedHello: false},
		{method: 11, variant: 0, oversizedHello: false},
		{method: 12, variant: 0, observationOnly: true},
		{method: 13, variant: 0, observationOnly: true},
		{method: 14, variant: 0},
		{method: 15, variant: 0},
		{method: 15, variant: 1},
		{method: 16, variant: 0},
		{method: 17, variant: 0},
		{method: 18, variant: 0},
		{method: 19, variant: 0},
		{method: 20, variant: 0},
	}

	for idx, tc := range cases {
		name := fmt.Sprintf("M%02d_V%d", tc.method, tc.variant)
		t.Run(name, func(t *testing.T) {
			port := 18100 + idx
			listen := fmt.Sprintf("127.0.0.1:%d", port)
			cfg := experiment.Config{
				Method:    tc.method,
				Variant:   tc.variant,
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
					ObservationOnly:   tc.observationOnly,
					Authorized:        true,
				},
			}
			if tc.method >= 1 && tc.method <= 5 {
				cfg.Browser.DecoySNI = decoySNI
			}

			// Start manual proxy via the real HTTP API.
			payload, _ := json.Marshal(cfg)
			startReq := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/start", strings.NewReader(string(payload)))
			startReq.Host = "localhost"
			startReq.Header.Set("X-Medo-Token", s.Token)
			startResp := httptest.NewRecorder()
			s.Handler().ServeHTTP(startResp, startReq)
			if startResp.Code != 200 {
				t.Fatalf("proxy/start HTTP %d: %s", startResp.Code, startResp.Body.String())
			}
			var startStatus map[string]any
			_ = json.Unmarshal(startResp.Body.Bytes(), &startStatus)
			if startStatus["State"] != "RUNNING" {
				t.Fatalf("proxy not RUNNING: %s", startResp.Body.String())
			}

			// Connect through the proxy with a real TLS ClientHello (either oversized 1893B PQ-like or real Go TLS 1.3).
			conn, dialErr := net.DialTimeout("tcp4", listen, 3*time.Second)
			if dialErr != nil {
				t.Fatalf("dial local proxy: %v", dialErr)
			}
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			_, _ = fmt.Fprintf(conn, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", targetHost, targetHost)
			reader := bufio.NewReader(conn)
			resp, respErr := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
			if respErr != nil || resp.StatusCode != 200 {
				_ = conn.Close()
				t.Fatalf("CONNECT failed: err=%v resp=%+v", respErr, resp)
			}
			tlsResult := "skipped"
			if tc.oversizedHello {
				hello, err := packet.BuildClientHello(targetHost, 1888)
				if err != nil {
					t.Fatal(err)
				}
				rec := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
				if _, err := conn.Write(rec); err != nil {
					tlsResult = fmt.Sprintf("write err: %v", err)
				} else {
					buf := make([]byte, 512)
					_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
					n, rerr := reader.Read(buf)
					tlsResult = fmt.Sprintf("sent=%dB read=%dB err=%v", len(rec), n, rerr)
				}
				_ = conn.Close()
			} else {
				tlsConn := tls.Client(&bufferedTunnelConn{Conn: conn, reader: reader}, &tls.Config{
					ServerName: targetHost,
					MinVersion: tls.VersionTLS12,
				})
				hsCtx, hsCancel := context.WithTimeout(context.Background(), 6*time.Second)
				hsErr := tlsConn.HandshakeContext(hsCtx)
				hsCancel()
				if hsErr != nil {
					tlsResult = fmt.Sprintf("tls_handshake_err=%v", hsErr)
				} else {
					tlsResult = fmt.Sprintf("TLS_OK(%s)", tls.VersionName(tlsConn.ConnectionState().Version))
				}
				_ = tlsConn.Close()
			}

			// Give capture a moment to settle, then stop and save report.
			time.Sleep(400 * time.Millisecond)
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
			outcome := ""
			validated := ""
			transmitted := ""
			liveErrs := []string{}
			if finalStatus.Result != nil {
				outcome = finalStatus.Result.Outcome
				if finalStatus.Result.Live != nil {
					validated = finalStatus.Result.Live.Outcome.Validated
					transmitted = finalStatus.Result.Live.Outcome.Transmitted
					liveErrs = finalStatus.Result.Live.Errors
				}
			}
			t.Logf("[%s] state=%s outcome=%s validated=%q transmitted=%q tls=%s err=%q liveErrs=%v",
				name, finalStatus.State, outcome, validated, transmitted, tlsResult, finalStatus.Error, liveErrs)
			if finalStatus.State == "FAILED" || outcome == "FAILED" {
				if finalStatus.Result != nil && finalStatus.Result.Live != nil {
					pJSON, _ := json.MarshalIndent(finalStatus.Result.Live.Plans, "", "  ")
					t.Logf("[%s] Live.Plans: %s", name, string(pJSON))
					if extra, ok := finalStatus.Result.Live.Browser.(map[string]any); ok {
						t.Logf("[%s] Live.Browser keys: %v", name, extra)
					}
				}
				rows, count, _ := s.Capture.Packets("", 0, 0, 50)
				t.Logf("[%s] Capture packets total=%d showing=%d", name, count, len(rows))
				for _, row := range rows {
					t.Logf("  pkt #%d %s:%d -> %s:%d proto=%s flags=%s seq=%d len=%d payload=%d ttl=%d csum=%s trunc=%v frag=%v",
						row.Number, row.Source, row.SrcPort, row.Destination, row.DstPort, row.Protocol, row.Flags, row.Seq, row.Length, row.PayloadLength, row.TTL, row.Checksum, row.Truncated, row.Fragmented)
				}
			}
			if finalStatus.State == "FAILED" || outcome == "FAILED" {
				t.Errorf("[%s] FAILED: err=%q liveErrs=%v", name, finalStatus.Error, liveErrs)
			}
		})
	}
}


func TestLiveAllVariantsMethods1To20OverWlp8s0(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_ALL_1_20") != "1" {
		t.Skip("opt-in all-variants live wlp8s0 test suite")
	}
	targetURL := os.Getenv("MEDODPI_LIVE_TARGET")
	if targetURL == "" {
		targetURL = "https://www.youtube.com/"
	}
	targetHost := "www.youtube.com"
	decoySNI := "www.example.org"
	if strings.Contains(targetURL, "example.com") {
		targetHost = "example.com"
		decoySNI = "example.org"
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
	port := 18200
	for _, row := range methods {
		id := row["ID"].(int)
		if id < 1 || id > 20 {
			continue
		}
		variants := row["BrowserVariants"].([]int)
		obsOnly := row["ObservationOnly"].(bool)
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
						URL:               targetURL,
						Mode:              "DIRECT",
						Interface:         "any",
						OutboundInterface: outboundIface,
						DOHURL:            "auto",
						ObservationOnly:   obsOnly,
						Authorized:        true,
					},
				}
				if id >= 1 && id <= 5 {
					cfg.Browser.DecoySNI = decoySNI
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
				_, _ = fmt.Fprintf(conn, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", targetHost, targetHost)
				reader := bufio.NewReader(conn)
				resp, respErr := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
				if respErr != nil || resp.StatusCode != 200 {
					_ = conn.Close()
					t.Fatalf("CONNECT failed: err=%v resp=%+v", respErr, resp)
				}
				tlsResult := ""
				// Use oversized ~1893B ClientHello for methods 1..6 and 9, and real TLS for others
				// (Also test 1893B for M7 to stress 1-byte records on PQ ClientHello!)
				if (id >= 1 && id <= 6) || id == 7 || id == 9 {
					hello, err := packet.BuildClientHello(targetHost, 1888)
					if err != nil {
						t.Fatal(err)
					}
					rec := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
					if _, err := conn.Write(rec); err != nil {
						tlsResult = fmt.Sprintf("write err: %v", err)
					} else {
						buf := make([]byte, 512)
						_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
						n, rerr := reader.Read(buf)
						tlsResult = fmt.Sprintf("pq_sent=%dB read=%dB err=%v", len(rec), n, rerr)
					}
					_ = conn.Close()
				} else {
					tlsConn := tls.Client(&bufferedTunnelConn{Conn: conn, reader: reader}, &tls.Config{
						ServerName: targetHost,
						MinVersion: tls.VersionTLS12,
					})
					hsCtx, hsCancel := context.WithTimeout(context.Background(), 6*time.Second)
					hsErr := tlsConn.HandshakeContext(hsCtx)
					hsCancel()
					if hsErr != nil {
						tlsResult = fmt.Sprintf("tls_err=%v", hsErr)
					} else {
						tlsResult = fmt.Sprintf("TLS_OK(%s)", tls.VersionName(tlsConn.ConnectionState().Version))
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
				t.Logf("[%s] state=%s outcome=%s validated=%q transmitted=%q tls=%s err=%q liveErrs=%v",
					name, finalStatus.State, outcome, validated, transmitted, tlsResult, finalStatus.Error, liveErrs)
				if finalStatus.State == "FAILED" || outcome == "FAILED" || validated == "" || validated == "NOT_VALIDATED" {
					rows, count, _ := s.Capture.Packets("", 0, 0, 40)
					t.Logf("[%s] Capture packets total=%d showing=%d", name, count, len(rows))
					for _, p := range rows {
						t.Logf("  pkt #%d %s:%d -> %s:%d flags=%s seq=%d ack=%d len=%d payload=%d ttl=%d csum=%s",
							p.Number, p.Source, p.SrcPort, p.Destination, p.DstPort, p.Flags, p.Seq, p.Ack, p.Length, p.PayloadLength, p.TTL, p.Checksum)
					}
					t.Errorf("[%s] FAILED or NOT_VALIDATED: state=%s outcome=%s validated=%q err=%q liveErrs=%v",
						name, finalStatus.State, outcome, validated, finalStatus.Error, liveErrs)
				}
			})
		}
	}
}


func TestLiveWireAuditMethods1To20(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_WIRE_AUDIT") != "1" {
		t.Skip("opt-in wire audit")
	}
	targetURL := "https://www.youtube.com/"
	targetHost := "www.youtube.com"
	decoySNI := "www.example.org"
	outboundIface := "wlp8s0"

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Inspect actual packets for representative tricky methods:
	// M01_V0, M06_V0, M06_V2, M06_V3, M08_V0, M09_V0, M11_V0, M14_V0, M15_V0, M16_V0, M17_V0, M18_V0, M19_V0, M20_V0
	cases := []struct {
		id, v int
		pq    bool
	}{
		{1, 0, true},
		{6, 0, true},
		{6, 2, true},
		{6, 3, true},
		{8, 0, false},
		{9, 0, true},
		{11, 0, false},
		{14, 0, false},
		{15, 0, false},
		{16, 0, false},
		{17, 0, false},
		{18, 0, false},
		{19, 0, false},
		{20, 0, false},
	}
	for idx, tc := range cases {
		name := fmt.Sprintf("Audit_M%02d_V%d", tc.id, tc.v)
		t.Run(name, func(t *testing.T) {
			listen := fmt.Sprintf("127.0.0.1:%d", 18400+idx)
			cfg := experiment.Config{
				Method:    tc.id,
				Variant:   tc.v,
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
			if tc.id >= 1 && tc.id <= 5 {
				cfg.Browser.DecoySNI = decoySNI
			}
			payload, _ := json.Marshal(cfg)
			startReq := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/start", strings.NewReader(string(payload)))
			startReq.Host = "localhost"
			startReq.Header.Set("X-Medo-Token", s.Token)
			startResp := httptest.NewRecorder()
			s.Handler().ServeHTTP(startResp, startReq)
			if startResp.Code != 200 {
				t.Fatalf("start %d: %s", startResp.Code, startResp.Body.String())
			}
			conn, err := net.DialTimeout("tcp4", listen, 3*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			_, _ = fmt.Fprintf(conn, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", targetHost, targetHost)
			reader := bufio.NewReader(conn)
			resp, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
			if err != nil || resp.StatusCode != 200 {
				t.Fatalf("CONNECT: %v %+v", err, resp)
			}
			if tc.pq {
				hello, _ := packet.BuildClientHello(targetHost, 1888)
				rec := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
				_, _ = conn.Write(rec)
				buf := make([]byte, 256)
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				_, _ = reader.Read(buf)
				_ = conn.Close()
			} else {
				tlsConn := tls.Client(&bufferedTunnelConn{Conn: conn, reader: reader}, &tls.Config{ServerName: targetHost, MinVersion: tls.VersionTLS12})
				hsCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = tlsConn.HandshakeContext(hsCtx)
				cancel()
				_ = tlsConn.Close()
			}
			time.Sleep(350 * time.Millisecond)
			stopReq := httptest.NewRequest("POST", "/api/v1/live/browser/proxy/stop", nil)
			stopReq.Host = "localhost"
			stopReq.Header.Set("X-Medo-Token", s.Token)
			stopResp := httptest.NewRecorder()
			s.Handler().ServeHTTP(stopResp, stopReq)
			var st struct {
				State  string
				Error  string
				Result *experiment.Result
			}
			_ = json.Unmarshal(stopResp.Body.Bytes(), &st)
			t.Logf("=== %s state=%s err=%q ===", name, st.State, st.Error)
			if st.Result != nil && st.Result.Live != nil {
				if br, ok := st.Result.Live.Browser.(map[string]any); ok {
					if tcpRep, ok := br["TCP"]; ok && tcpRep != nil {
						b, _ := json.Marshal(tcpRep)
						t.Logf("TCP report: %s", string(b))
					}
				}
			}
			rows, count, _ := s.Capture.Packets("", 0, 0, 40)
			t.Logf("Capture total=%d:", count)
			for _, p := range rows {
				if p.Source == "127.0.0.1" && p.Destination == "127.0.0.1" {
					continue
				}
				t.Logf("  #%02d %s:%d -> %s:%d flags=%-4s seq=%-10d ack=%-10d win=%-5d len=%-4d pay=%-4d ttl=%-3d csum=%s",
					p.Number, p.Source, p.SrcPort, p.Destination, p.DstPort, p.Flags, p.Seq, p.Ack, p.Window, p.Length, p.PayloadLength, p.TTL, p.Checksum)
			}
		})
	}
}
