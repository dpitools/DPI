package server

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"medodpi/internal/experiment"
)

func withBrowserTestDNS(t *testing.T, records ...string) <-chan dnsmessage.Type {
	t.Helper()
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	types := make(chan dnsmessage.Type, 32)
	done := make(chan struct{})
	go func() {
		defer close(done)
		buffer := make([]byte, 4096)
		for {
			n, peer, err := server.ReadFrom(buffer)
			if err != nil {
				return
			}
			var query dnsmessage.Message
			if err := query.Unpack(buffer[:n]); err != nil {
				continue
			}
			response := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, RecursionAvailable: true}, Questions: query.Questions}
			for _, question := range query.Questions {
				select {
				case types <- question.Type:
				default:
				}
				if question.Type != dnsmessage.TypeA {
					continue
				}
				for _, record := range records {
					ip := net.ParseIP(record).To4()
					if ip == nil {
						continue
					}
					var address [4]byte
					copy(address[:], ip)
					response.Answers = append(response.Answers, dnsmessage.Resource{
						Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET},
						Body:   &dnsmessage.AResource{A: address},
					})
				}
			}
			packet, err := response.Pack()
			if err == nil {
				_, _ = server.WriteTo(packet, peer)
			}
		}
	}()
	previous := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp4", server.LocalAddr().String())
	}}
	t.Cleanup(func() {
		net.DefaultResolver = previous
		_ = server.Close()
		<-done
	})
	return types
}

func TestBrowserIPv4DNSUsesARecordsAndFiltersMixedAnswers(t *testing.T) {
	types := withBrowserTestDNS(t, "127.0.0.1", "8.8.8.8", "1.1.1.1", "8.8.8.8")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	addresses, err := publicBrowserAddresses(ctx, "mixed.example.test", "443")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"8.8.8.8:443", "1.1.1.1:443"}
	if !reflect.DeepEqual(addresses, want) {
		t.Fatalf("public IPv4 answers = %v, want %v", addresses, want)
	}
	queriedA := false
	for {
		select {
		case qtype := <-types:
			if qtype != dnsmessage.TypeA {
				t.Fatalf("IPv6 DNS query issued: %v", qtype)
			}
			queriedA = true
		default:
			if !queriedA {
				t.Fatal("resolver did not perform an A lookup")
			}
			return
		}
	}
}

func TestBrowserIPv4DialRetriesOnlyPinnedAnswersAndChecksEachRoute(t *testing.T) {
	addresses := []string{"8.8.8.8:443", "1.1.1.1:443", "9.9.9.9:443"}
	var routes, dials []string
	var networks []string
	peer := make(chan net.Conn, 1)
	got, err := dialBrowserIPv4(context.Background(), "tcp", addresses,
		func(_ context.Context, network, address string) (net.Conn, error) {
			networks = append(networks, network)
			dials = append(dials, address)
			if address == "1.1.1.1:443" {
				return nil, fmt.Errorf("injected first-address failure")
			}
			client, server := net.Pipe()
			peer <- server
			return client, nil
		},
		func(address string) error {
			routes = append(routes, address)
			if address == "8.8.8.8" {
				return fmt.Errorf("injected wrong route")
			}
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	defer (<-peer).Close()
	if !reflect.DeepEqual(routes, []string{"8.8.8.8", "1.1.1.1", "9.9.9.9"}) {
		t.Fatalf("route checks = %v", routes)
	}
	if !reflect.DeepEqual(dials, []string{"1.1.1.1:443", "9.9.9.9:443"}) {
		t.Fatalf("dial attempts = %v", dials)
	}
	if !reflect.DeepEqual(networks, []string{"tcp4", "tcp4"}) {
		t.Fatalf("dial networks = %v", networks)
	}
}

func TestBrowserIPv4FiltersIPv6PrivateAndScopedAnswers(t *testing.T) {
	ips := []net.IPAddr{
		{IP: net.ParseIP("2001:4188:2:600:10:10:34:35")},
		{IP: net.ParseIP("127.0.0.1")},
		{IP: net.ParseIP("10.0.0.1")},
		{IP: net.ParseIP("169.254.1.1")},
		{IP: net.ParseIP("8.8.4.4"), Zone: "zone"},
		{IP: net.ParseIP("8.8.8.8")},
		{IP: net.ParseIP("1.1.1.1")},
		{IP: net.ParseIP("8.8.8.8")},
	}
	if got, want := browserIPv4Addresses(ips, true), []string{"8.8.8.8", "1.1.1.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("public IPv4 candidates = %v, want %v", got, want)
	}
}

func TestBrowserIPv4DialUsesRealIPv4Socket(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dialBrowserIPv4(ctx, "tcp", []string{listener.Addr().String()}, (&net.Dialer{}).DialContext, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); !ok || addr.IP.To4() == nil {
		t.Fatalf("direct TCP socket used an IPv6 destination: %v", conn.RemoteAddr())
	}
	_ = listener.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = peer.Close()
}

func TestBrowserIPv4DialRejectsIPv6AndCancelsWithoutFallback(t *testing.T) {
	for _, network := range []string{"tcp6", "udp6"} {
		called := false
		if conn, err := dialBrowserIPv4(context.Background(), network, []string{"8.8.8.8:443"}, func(context.Context, string, string) (net.Conn, error) {
			called = true
			return nil, nil
		}, nil); err == nil || conn != nil || called {
			t.Fatalf("IPv6 network %q was attempted: conn=%v err=%v called=%t", network, conn, err, called)
		}
	}
	for _, address := range []string{"[2606:4700:4700::1111]:443", "example.test:443"} {
		called := false
		if _, err := dialBrowserIPv4(context.Background(), "tcp4", []string{address}, func(context.Context, string, string) (net.Conn, error) {
			called = true
			return nil, nil
		}, nil); err == nil || called {
			t.Fatalf("non-pinned IPv4 target %q was attempted", address)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	var attempts int
	_, err := dialBrowserIPv4(ctx, "tcp4", []string{"8.8.8.8:443", "1.1.1.1:443"}, func(context.Context, string, string) (net.Conn, error) {
		attempts++
		cancel()
		return nil, fmt.Errorf("cancelled first attempt")
	}, nil)
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("cancelled dial retried: attempts=%d err=%v", attempts, err)
	}
}

func TestBrowserIPv4PolicyRejectsIPv6OnlyVariants(t *testing.T) {
	for _, c := range []experiment.Config{
		{Method: 49},
		{Method: 57, Variant: 1},
		{Method: 50, Variant: 1},
		{Method: 37, TCPResearch: &experiment.TCPResearchConfig{IPVersion: 6}},
	} {
		if err := browserIPv4Policy(c); err == nil {
			t.Fatalf("IPv6 live browser variant accepted: %+v", c)
		}
	}
	for _, c := range []experiment.Config{{Method: 48, Variant: 0}, {Method: 57, Variant: 4}, {Method: 50, Variant: 0}} {
		if err := browserIPv4Policy(c); err != nil {
			t.Fatalf("IPv4 variant rejected: %+v: %v", c, err)
		}
	}
	if network, err := browserIPv4Network("udp"); err != nil || network != "udp4" {
		t.Fatalf("QUIC socket network = %q, %v", network, err)
	}
}

func TestBrowserConnectionErrorIgnoresIntentionalCancellation(t *testing.T) {
	b := browserRun{
		s: &Server{Experiments: &experiment.Manager{}},
		r: &experiment.Result{Live: &experiment.LiveExecution{}},
	}
	b.connectionError(context.Canceled)
	b.connectionError(fmt.Errorf("upstream stopped: %w", context.Canceled))
	if len(b.r.Live.Errors) != 0 {
		t.Fatalf("intentional STOP errors were published: %v", b.r.Live.Errors)
	}
	b.connectionError(fmt.Errorf("dial tcp4: %w", io.ErrUnexpectedEOF))
	if len(b.r.Live.Errors) != 1 || !strings.Contains(b.r.Live.Errors[0], io.ErrUnexpectedEOF.Error()) {
		t.Fatalf("real connection error was suppressed: %v", b.r.Live.Errors)
	}
}

func TestBrowserHTTPProxyRetriesPinnedIPv4CONNECT(t *testing.T) {
	types := withBrowserTestDNS(t, "8.8.8.8", "1.1.1.1")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	requests := make(chan []string, 1)
	serverErr := make(chan error, 1)
	go func() {
		var targets []string
		for i := 0; i < 2; i++ {
			conn, err := listener.Accept()
			if err != nil {
				serverErr <- err
				return
			}
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			request, err := http.ReadRequest(bufio.NewReader(conn))
			if err != nil {
				_ = conn.Close()
				serverErr <- err
				return
			}
			targets = append(targets, request.Host)
			if i == 0 {
				_, err = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
			} else {
				_, err = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\nTUNNEL")
			}
			_ = conn.Close()
			if err != nil {
				serverErr <- err
				return
			}
		}
		requests <- targets
		serverErr <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b := browserRun{ctx: ctx, c: experiment.Config{Browser: &experiment.BrowserConfig{
		URL: "https://main.example.test/", Mode: "VPN_PROXY", Proxy: "http://" + listener.Addr().String(),
	}}}
	conn, err := b.dialUpstream("cdn.example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	response := make([]byte, len("TUNNEL"))
	if _, err := io.ReadFull(conn, response); err != nil || string(response) != "TUNNEL" {
		t.Fatalf("successful CONNECT tunnel = %q, %v", response, err)
	}
	select {
	case got := <-requests:
		want := []string{"8.8.8.8:443", "1.1.1.1:443"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("proxy CONNECT targets = %v, want %v", got, want)
		}
	case <-ctx.Done():
		t.Fatal("proxy did not receive both pinned IPv4 attempts")
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case qtype := <-types:
			if qtype != dnsmessage.TypeA {
				t.Fatalf("VPN proxy destination lookup queried type %v", qtype)
			}
		default:
			return
		}
	}
}

func TestBrowserSOCKSProxyUsesNumericIPv4Target(t *testing.T) {
	withBrowserTestDNS(t, "127.0.0.1", "8.8.8.8")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_ = listener.(*net.TCPListener).SetDeadline(time.Now().Add(2 * time.Second))
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		header := make([]byte, 2)
		if _, err = io.ReadFull(conn, header); err == nil {
			methods := make([]byte, int(header[1]))
			_, err = io.ReadFull(conn, methods)
		}
		if err == nil {
			_, err = conn.Write([]byte{5, 0})
		}
		request := make([]byte, 10)
		if err == nil {
			_, err = io.ReadFull(conn, request)
		}
		if err == nil && (request[0] != 5 || request[1] != 1 || request[3] != 1 || net.IP(request[4:8]).String() != "8.8.8.8" || binary.BigEndian.Uint16(request[8:10]) != 443) {
			err = fmt.Errorf("SOCKS destination was not the checked IPv4 address: %v", request)
		}
		if err == nil {
			_, err = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80})
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b := browserRun{ctx: ctx, c: experiment.Config{Browser: &experiment.BrowserConfig{
		URL: "https://main.example.test/", Mode: "VPN_PROXY", Proxy: "socks5://" + listener.Addr().String(),
	}}}
	conn, err := b.dialUpstream("cdn.example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestPrivateOnlyBrowserDestinationExplainsDNSFailure(t *testing.T) {
	addresses, err := publicBrowserAddresses(context.Background(), "10.10.34.35", "443")
	if len(addresses) != 0 || err == nil || !strings.Contains(err.Error(), "10.10.34.35") || !strings.Contains(err.Error(), "public IPv4") {
		t.Fatalf("unexpected destination or diagnostic: %v %v", addresses, err)
	}
}
