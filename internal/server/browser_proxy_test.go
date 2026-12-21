package server

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"medodpi/internal/experiment"
)

func TestBrowserHTTPProxyPreservesBufferedTunnelData(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, err = http.ReadRequest(bufio.NewReader(conn))
		if err == nil {
			// Send the response headers and initial tunnel bytes together so the
			// HTTP parser can read ahead into the tunnel stream.
			_, err = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\ntunnel greeting")
		}
		if err == nil {
			_, err = io.Copy(io.Discard, conn)
		}
		if err == nil {
			_, err = io.WriteString(conn, "response after half-close")
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b := browserRun{ctx: ctx, directIP: "8.8.8.8", c: experiment.Config{Browser: &experiment.BrowserConfig{
		URL: "https://example.test/", Mode: "VPN_PROXY", Proxy: "http://" + listener.Addr().String(),
	}}}
	conn, err := b.dialUpstream("example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	got := make([]byte, len("tunnel greeting"))
	_, err = io.ReadFull(conn, got)
	if err != nil || string(got) != "tunnel greeting" {
		t.Fatalf("initial tunnel bytes lost: got %q, error %v", got, err)
	}
	if err := conn.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	got, err = io.ReadAll(conn)
	if err != nil || string(got) != "response after half-close" {
		t.Fatalf("half-close did not preserve response: got %q, error %v", got, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPublicBrowserAddressPinsPublicIPFromMixedDNSAnswer(t *testing.T) {
	dns, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, peer, err := dns.ReadFrom(buf)
			if err != nil {
				return
			}
			var query dnsmessage.Message
			if query.Unpack(buf[:n]) != nil {
				continue
			}
			response := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, RecursionAvailable: true}, Questions: query.Questions}
			for _, question := range query.Questions {
				if question.Type == dnsmessage.TypeA {
					for _, ip := range [][4]byte{{127, 0, 0, 1}, {8, 8, 8, 8}} {
						response.Answers = append(response.Answers, dnsmessage.Resource{
							Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET},
							Body:   &dnsmessage.AResource{A: ip},
						})
					}
				}
			}
			if packet, err := response.Pack(); err == nil {
				_, _ = dns.WriteTo(packet, peer)
			}
		}
	}()
	defer func() { _ = dns.Close(); <-done }()
	original := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", dns.LocalAddr().String())
	}}
	defer func() { net.DefaultResolver = original }()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	address, err := publicBrowserAddress(ctx, "mixed.example.", "443")
	if err != nil || address != "8.8.8.8:443" {
		t.Fatalf("mixed DNS answer must pin the checked public IP: %q, %v", address, err)
	}
}

func TestPublicBrowserAddressPinsCheckedIP(t *testing.T) {
	for _, host := range []string{"8.8.8.8"} {
		address, err := publicBrowserAddress(context.Background(), host, "443")
		if err != nil || address != net.JoinHostPort(host, "443") {
			t.Fatalf("checked address not retained for %s: %q, %v", host, address, err)
		}
	}
	for _, host := range []string{"127.0.0.1", "10.0.0.1", "::1", "fc00::1", "2606:4700:4700::1111", "169.254.1.1", "224.0.0.1", "0.0.0.0"} {
		if address, err := publicBrowserAddress(context.Background(), host, "443"); err == nil {
			t.Fatalf("non-public destination %s accepted as %s", host, address)
		}
	}
}

func TestBrowserStopCancelsPendingProxyHandshake(t *testing.T) {
	for _, scheme := range []string{"http", "socks5"} {
		t.Run(scheme, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			b := browserRun{ctx: ctx, directIP: "8.8.8.8", c: experiment.Config{Browser: &experiment.BrowserConfig{
				URL: "https://example.test/", Mode: "VPN_PROXY", Proxy: scheme + "://" + listener.Addr().String(),
			}}}
			result := make(chan error, 1)
			go func() {
				conn, err := b.dialUpstream("example.test:443")
				if conn != nil {
					_ = conn.Close()
				}
				result <- err
			}()
			_ = listener.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
			conn, err := listener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			// The proxy accepted TCP, but deliberately never completes CONNECT
			// or SOCKS negotiation. STOP must also cancel this unowned socket.
			b.cancelTunnels()
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("stalled proxy handshake unexpectedly succeeded")
				}
			case <-time.After(time.Second):
				t.Fatal("STOP did not cancel the pending proxy handshake")
			}
		})
	}
}

func TestBrowserCONNECTRejectsInvalidAuthorityBeforeHijack(t *testing.T) {
	b := browserRun{ctx: context.Background(), c: experiment.Config{Browser: &experiment.BrowserConfig{
		URL: "https://example.test", Mode: "DIRECT",
	}}}
	for _, authority := range []string{"example.test", "example.test:0", "example.test:65536", ":443", "example.test:https", "example.test:443/path"} {
		t.Run(authority, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodConnect, "http://example.test/", nil)
			request.Host = authority
			response := httptest.NewRecorder()
			b.handleCONNECT(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid authority accepted: status %d", response.Code)
			}
		})
	}
}

func TestBrowserPacketAdaptersRejectUnselectedAuthorities(t *testing.T) {
	for _, method := range experiment.Methods() {
		if method.ID > 5 && !experiment.BrowserTCPMethod(method.ID) {
			continue
		}
		for _, browser := range []string{"chromium", "manual"} {
			t.Run(fmt.Sprintf("method%d/%s", method.ID, browser), func(t *testing.T) {
				b := browserRun{ctx: context.Background(), c: experiment.Config{Method: method.ID, Browser: &experiment.BrowserConfig{
					Browser: browser, URL: "https://selected.example/", Mode: "DIRECT",
				}}}
				request := httptest.NewRequest(http.MethodConnect, "http://background.example:443/", nil)
				request.Host = "background.example:443"
				response := httptest.NewRecorder()
				b.handleCONNECT(response, request)
				if response.Code != http.StatusForbidden {
					t.Fatalf("unselected destination accepted before tunnel ownership: %d", response.Code)
				}
				if browser == "manual" {
					c := b.c
					c.Trials, c.Execution, c.Confirmed = 1, "live", true
					config := *c.Browser
					config.URL, config.Listen, config.Interface, config.Authorized = "", "127.0.0.1:18080", "any", true
					c.Browser = &config
					if err := validateBrowserRequest(c); err == nil {
						t.Fatal("packet adapter accepted an unscoped manual session")
					}
				}
				if conn, err := b.dialUpstream("background.example:443"); err == nil || !strings.Contains(err.Error(), "selected test hostname") {
					if conn != nil {
						_ = conn.Close()
					}
					t.Fatalf("unselected packet path reached upstream resolution: %v", err)
				}
			})
		}
	}
}
