package experiment

import (
	"context"
	"medodpi/internal/protocol/httpengine"
	"net"
	"runtime"
	"testing"
	"time"
)

func TestHTTP2LocalEndpointUsesRealH2CServer(t *testing.T) {
	c := defaults(Config{Method: 27})
	a, e := makeAdvancedArtifacts(c)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, r, e := runHTTP2Local(ctx, c, a)
	if e != nil {
		t.Fatal(e)
	}
	for _, observation := range []*EndpointObservation{b, r} {
		if observation == nil || !observation.ProtocolAccepted || !observation.HandshakeComplete || !observation.ApplicationSucceeded {
			t.Fatalf("h2c exchange failed: %+v", observation)
		}
		if observation.Method != "GET" || observation.RequestTarget != "/research" || observation.Host != "endpoint.test" {
			t.Fatalf("h2c request mismatch: %+v", observation)
		}
		if observation.ResponseSHA256 != observation.ExpectedResponseSHA256 || observation.RequestSHA256 == "" {
			t.Fatal("missing hash verification")
		}
		host, _, e := net.SplitHostPort(observation.Address)
		if e != nil || host != "127.0.0.1" {
			t.Fatal("non-loopback h2c server")
		}
	}
}
func TestHTTP2LocalMalformedCandidateAndCancellation(t *testing.T) {
	valid, _ := httpengine.Case(27, 0)
	for _, input := range [][]byte{valid[:len(valid)-1], []byte("GET / HTTP/1.1\r\nHost: endpoint.test\r\n\r\n")} {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		b, r, _ := runHTTP2Local(ctx, Config{Method: 27}, advancedArtifacts{Input: input})
		cancel()
		if b == nil || !b.ApplicationSucceeded {
			t.Fatalf("h2c baseline failed: %+v", b)
		}
		if r == nil || r.ApplicationSucceeded {
			t.Fatal("malformed h2c input accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e := runHTTP2Local(ctx, Config{}, advancedArtifacts{}); e == nil {
		t.Fatal("pre-cancelled h2c endpoint started")
	}
}

func TestDisposableProtocolEndpointsReleaseGoroutines(t *testing.T) {
	before := runtime.NumGoroutine()
	for i := 0; i < 8; i++ {
		for _, transport := range []string{"udp", "tcp"} {
			c := defaults(Config{Method: 30, Variant: 1, Transport: transport})
			a, e := makeAdvancedArtifacts(c)
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			b, r, e := runDNSLocal(ctx, c, a)
			cancel()
			if e != nil || !b.ApplicationSucceeded || !r.ApplicationSucceeded {
				t.Fatal("repeated DNS lifecycle failed", e)
			}
		}
		c := defaults(Config{Method: 27})
		a, e := makeAdvancedArtifacts(c)
		if e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		b, r, e := runHTTP2Local(ctx, c, a)
		cancel()
		if e != nil || !b.ApplicationSucceeded || !r.ApplicationSucceeded {
			t.Fatal("repeated h2c lifecycle failed", e)
		}
	}
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before+4 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > before+4 {
		t.Fatalf("endpoint goroutines retained: before=%d after=%d", before, got)
	}
}
