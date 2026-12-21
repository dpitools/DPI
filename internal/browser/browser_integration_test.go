package browser_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"medodpi/internal/browser"
	"medodpi/internal/experiment"
)

// Real Chromium, a controlled HTTPS endpoint and an actual CONNECT proxy.
// It uses no VPN or public network, and is opt-in because it launches a browser.
func TestChromiumControlledLoopback(t *testing.T) {
	if os.Getenv("MEDODPI_BROWSER_LAB") != "1" {
		t.Skip("requires explicitly enabled normal-user local browser laboratory")
	}
	if os.Geteuid() == 0 {
		t.Fatal("browser sandbox requires a normal user")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Medo-Run-ID", r.URL.Query().Get("__medodpi_run"))
		w.Header().Set("X-Medo-Peer-IP", "127.0.0.1")
		fmt.Fprint(w, "<!doctype html><title>Owned MedoDPI browser test</title><p>Controlled endpoint</p>")
	}))
	defer server.Close()
	pin := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	for _, id := range []int{7, 37, 38, 39} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			observed := make(chan experiment.BrowserTLSPlan, 1)
			errors := make(chan error, 4)
			u, _ := url.Parse(server.URL)
			testTarget := "example.test:" + u.Port()
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "CONNECT" || r.Host != testTarget {
					http.Error(w, "unauthorized", 403)
					return
				}
				client, buffer, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				defer client.Close()
				_ = client.SetDeadline(time.Now().Add(15 * time.Second))
				_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
				_ = buffer.Flush()
				header := make([]byte, 5)
				if _, err = io.ReadFull(buffer, header); err != nil {
					return
				}
				n := int(binary.BigEndian.Uint16(header[3:]))
				input := append([]byte(nil), header...)
				data := make([]byte, n)
				if _, err = io.ReadFull(buffer, data); err != nil {
					return
				}
				input = append(input, data...)
				c := experiment.Config{Method: id, Variant: 1}
				if id == 39 {
					c.Variant = 0
				}
				p, err := experiment.CalculateBrowserTLS(c, input)
				if err != nil {
					errors <- err
					return
				}
				if err = experiment.ValidateBrowserTLS(c, p); err != nil {
					errors <- err
					return
				}
				upstream, err := net.DialTimeout("tcp", u.Host, 2*time.Second)
				if err != nil {
					errors <- err
					return
				}
				defer upstream.Close()
				if _, err = upstream.Write(p.Candidate); err != nil {
					errors <- err
					return
				}
				observed <- p
				done := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, buffer); close(done) }()
				_, _ = io.Copy(client, upstream)
				_ = client.Close()
				_ = upstream.Close()
				<-done
			}))
			defer proxy.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			r, err := browser.Run(ctx, browser.LaunchConfig{ID: "chromium", SessionID: "owned-test", URL: "https://" + testTarget + "/?__medodpi_run=owned-test", Proxy: proxy.URL, Headless: true, CertificateSPKI: base64.StdEncoding.EncodeToString(pin[:])})
			select {
			case e := <-errors:
				t.Fatal(e)
			default:
			}
			if err != nil {
				t.Fatal(err)
			}
			if !r.ProxyConfigured || !r.MainDocumentLoaded || !r.PageLoadCompleted {
				t.Fatalf("actual browser telemetry incomplete: %+v", r)
			}
			select {
			case p := <-observed:
				if len(p.Original) == 0 {
					t.Fatal("no actual browser input")
				}
			default:
				t.Fatal("browser did not traverse method proxy")
			}
		})
	}
}
