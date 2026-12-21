package server

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	quic "github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"medodpi/internal/experiment"
)

func TestBrowserQUICEightStageOwnedLocalLaboratory(t *testing.T) {
	if os.Getenv("MEDODPI_BROWSER_PIPELINE_LAB") != "1" {
		t.Skip("requires explicit normal-user Chromium/capture laboratory; only loopback endpoints")
	}
	certServer := httptest.NewTLSServer(nil)
	cert := certServer.TLS.Certificates[0]
	pin := sha256.Sum256(certServer.Certificate().RawSubjectPublicKeyInfo)
	certServer.Close()
	root, err := os.MkdirTemp("", "medodpi-quic-browser-pipeline-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Evidence directory:", root)
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, c := range []experiment.Config{{Method: 50, Variant: 0}, {Method: 50, Variant: 1}, {Method: 45, Variant: 1}, {Method: 46, Variant: 0}, {Method: 46, Variant: 1}, {Method: 46, Variant: 3}, {Method: 46, Variant: 5}, {Method: 46, Variant: 10}} {
		t.Run(fmt.Sprintf("method%d/variant%d", c.Method, c.Variant), func(t *testing.T) {
			network, address, hostname := "udp4", "127.0.0.1:0", "localhost"
			if c.Method == 50 && c.Variant == 1 {
				network, address, hostname = "udp6", "[::1]:0", "ip6-localhost"
				ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), hostname)
				if err != nil || experiment.BrowserQUICIP(c, ips) == "" {
					t.Skip("local IPv6 hostname is not configured for this opt-in laboratory")
				}
			}
			udp, err := net.ListenPacket(network, address)
			if err != nil {
				t.Fatal(err)
			}
			defer udp.Close()
			endpoint := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}}, QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Medo-Run-ID", r.URL.Query().Get("__medodpi_run"))
				fmt.Fprint(w, "<!doctype html><title>Owned QUIC endpoint</title><p>Actual HTTP/3 browser request</p>")
			})}
			serveDone := make(chan error, 1)
			go func() { serveDone <- endpoint.Serve(udp) }()
			defer func() { _ = endpoint.Close(); _ = udp.Close(); <-serveDone }()
			_, port, _ := net.SplitHostPort(udp.LocalAddr().String())
			c.Trials, c.Execution, c.Confirmed, c.TimeoutMS, c.Transport = 1, "live", true, 30000, "udp"
			c.Browser = &experiment.BrowserConfig{Browser: "chromium", URL: "https://" + hostname + ":" + port + "/", Mode: "DIRECT", Interface: "any", Authorized: true, Headless: true, CertificateSPKI: base64.StdEncoding.EncodeToString(pin[:])}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			result, err := s.runExperiment(ctx, c)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.MarshalIndent(result, "", "  ")
			_ = os.WriteFile(filepath.Join(root, fmt.Sprintf("method%d-variant%d.json", c.Method, c.Variant)), raw, 0600)
			if result.Live == nil || result.Live.Status != "COMPLETED" || !result.Assessment.ApplicationSucceeded {
				t.Fatalf("browser QUIC pipeline failed: %s; evidence: method%d-variant%d.json", result.Error, c.Method, c.Variant)
			}
			for _, stage := range result.Live.Pipeline {
				if stage.State != "COMPLETED" {
					t.Fatalf("incomplete QUIC stage: %+v", stage)
				}
			}
			path := result.Live.NetworkPath.(browserPath)
			if !path.MethodBytesCaptured || len(path.Connections) != 1 || !path.Connections[0].CandidateCaptured || result.Live.Outcome.Validated != "METHOD_OPERATION_OBSERVED" || len(result.Live.Captures) != 2 {
				t.Fatalf("correlated QUIC socket/capture evidence missing: %s", raw)
			}
		})
	}
}
