package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	quic "github.com/quic-go/quic-go"
	"medodpi/internal/experiment"
	"medodpi/internal/protocol/quicengine"
)

func TestBrowserUDPEvidenceUsesNumericPortsAndExactTuple(t *testing.T) {
	payload := []byte("actual browser QUIC candidate")
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, SrcIP: net.IPv4(127, 0, 0, 1), DstIP: net.IPv4(127, 0, 0, 1), Protocol: layers.IPProtocolUDP}
	udp := &layers.UDP{SrcPort: 45987, DstPort: 47624}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	buffer := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, udp, gopacket.Payload(payload)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		client, server string
		want           bool
	}{
		{"127.0.0.1:45987", "127.0.0.1:47624", true},
		{"127.0.0.1:45986", "127.0.0.1:47624", false},
		{"127.0.0.1:45987", "127.0.0.1:47625", false},
		{"127.0.0.2:45987", "127.0.0.1:47624", false},
	} {
		if got := browserUDPPacketMatches(buffer.Bytes(), int(layers.LinkTypeRaw), payload, tc.client, tc.server, false); got != tc.want {
			t.Fatalf("tuple %s -> %s matched=%v want=%v", tc.client, tc.server, got, tc.want)
		}
	}
}

func TestBrowserUDPRelayCompletesRealQUICHandshake(t *testing.T) {
	for _, c := range []experiment.Config{{Method: 50, Variant: 0}, {Method: 45, Variant: 1}, {Method: 46, Variant: 1}, {Method: 46, Variant: 0}, {Method: 46, Variant: 3}, {Method: 46, Variant: 5}, {Method: 46, Variant: 10}} {
		t.Run(fmt.Sprintf("method%d/variant%d", c.Method, c.Variant), func(t *testing.T) {
			certServer := httptest.NewTLSServer(nil)
			cert := certServer.TLS.Certificates[0]
			certServer.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			listener, err := quic.ListenAddr("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"relay-test"}}, &quic.Config{Versions: []quic.Version{quic.Version1}})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			serverDone := make(chan error, 1)
			go func() {
				conn, e := listener.Accept(ctx)
				if e != nil {
					serverDone <- e
					return
				}
				stream, e := conn.AcceptStream(ctx)
				if e != nil {
					serverDone <- e
					return
				}
				buf := make([]byte, 4)
				_, e = io.ReadFull(stream, buf)
				if e == nil && string(buf) != "PING" {
					t.Errorf("wrong application bytes: %q", buf)
				}
				if e == nil {
					_, e = stream.Write([]byte("PONG"))
					stream.Close()
				}
				serverDone <- e
			}()
			upstream, err := (&net.Dialer{}).DialContext(ctx, "udp4", listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			plans := make(chan experiment.BrowserQUICPlan, 1)
			relay, err := newBrowserUDPRelay(ctx, upstream, c, func(_ *browserUDPRelay, p experiment.BrowserQUICPlan) error { plans <- p; return nil })
			if err != nil {
				t.Fatal(err)
			}
			defer relay.Close()
			// An invalid early peer cannot claim the relay.
			junk, err := net.Dial("udp4", relay.local.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			junk.Write([]byte("not an Initial"))
			junk.Close()
			conn, err := quic.DialAddr(ctx, relay.local.LocalAddr().String(), &tls.Config{InsecureSkipVerify: true, ServerName: "actual.test", NextProtos: []string{"relay-test"}}, &quic.Config{Versions: []quic.Version{quic.Version1}})
			if err != nil {
				relay.mu.Lock()
				t.Logf("relay err=%v first=%v rejected=%v plan=%v", relay.err, relay.firstRejected, relay.lastRejected, relay.plan != nil)
				relay.mu.Unlock()
				t.Fatal(err)
			}
			defer conn.CloseWithError(0, "")
			stream, err := conn.OpenStreamSync(ctx)
			if err != nil {
				t.Fatal(err)
			}
			stream.Write([]byte("PING"))
			stream.Close()
			response, err := io.ReadAll(stream)
			if err != nil || string(response) != "PONG" {
				t.Fatalf("response=%q err=%v", response, err)
			}
			if err = <-serverDone; err != nil {
				t.Fatal(err)
			}
			select {
			case p := <-plans:
				if err = experiment.ValidateBrowserQUIC(c, p); err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("no actual Initial plan")
			}
		})
	}
}

func TestBrowserUDPRelayWorkerFailureClosesBothSockets(t *testing.T) {
	for _, failRead := range []bool{false, true} {
		t.Run(fmt.Sprint(failRead), func(t *testing.T) {
			endpoint, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer endpoint.Close()
			upstream, err := net.Dial("udp4", endpoint.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			rejected := errors.New("input capture validation failed")
			relay, err := newBrowserUDPRelay(ctx, upstream, experiment.Config{Method: 50}, func(_ *browserUDPRelay, _ experiment.BrowserQUICPlan) error { return rejected })
			if err != nil {
				t.Fatal(err)
			}
			defer relay.Close()
			if failRead {
				_ = upstream.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
			} else {
				input, err := quicengine.Case(46, 1)
				if err != nil {
					t.Fatal(err)
				}
				client, err := net.Dial("udp4", relay.local.LocalAddr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				if _, err = client.Write(input); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-relay.done:
			case <-time.After(time.Second):
				t.Fatal("one failed relay worker stranded the other socket")
			}
			relay.mu.Lock()
			defer relay.mu.Unlock()
			if relay.err == nil || !failRead && !errors.Is(relay.err, rejected) {
				t.Fatalf("original relay failure was lost: %v", relay.err)
			}
		})
	}
}

func TestBrowserUDPRelayCancellationClosesWorkers(t *testing.T) {
	endpoint, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	upstream, err := net.Dial("udp4", endpoint.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	relay, err := newBrowserUDPRelay(ctx, upstream, experiment.Config{Method: 50}, func(_ *browserUDPRelay, p experiment.BrowserQUICPlan) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-relay.done:
	case <-time.After(time.Second):
		t.Fatal("relay workers survived cancellation")
	}
	relay.Close()
}
