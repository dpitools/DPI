//go:build linux

package experiment

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestBrowserTCPReceiverDeliversRealHandshake(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		for _, c := range []Config{{Method: 14}, {Method: 15}, {Method: 15, Variant: 1}, {Method: 15, Variant: 2}, {Method: 15, Variant: 3}, {Method: 15, Variant: 4}, {Method: 15, Variant: 5}, {Method: 16}, {Method: 16, Variant: 1}, {Method: 17}, {Method: 18}, {Method: 18, Variant: 1}, {Method: 18, Variant: 2}, {Method: 18, Variant: 3}, {Method: 19}, {Method: 23}} {
			t.Run(fmt.Sprintf("%s/%d/%d", network, c.Method, c.Variant), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
				defer cancel()
				interceptor, err := StartBrowserTCPInterceptor(ctx, c)
				if err != nil {
					t.Skipf("NFQUEUE integration unavailable: %v", err)
				}
				defer interceptor.Close()
				address := "127.0.0.1:0"
				if network == "tcp6" {
					address = "[::1]:0"
				}
				listener, err := net.Listen(network, address)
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
					conn.SetDeadline(time.Now().Add(2 * time.Second))
					payload := make([]byte, 4)
					if _, err = io.ReadFull(conn, payload); err == nil {
						if string(payload) != "PING" {
							err = fmt.Errorf("receiver changed application bytes: %q", payload)
						} else {
							_, err = conn.Write([]byte("PONG"))
						}
					}
					done <- err
				}()
				dialer := &net.Dialer{}
				interceptor.ConfigureDialer(dialer)
				conn, dialErr := dialer.DialContext(ctx, network, listener.Addr().String())
				success := false
				if dialErr == nil {
					conn.SetDeadline(time.Now().Add(2 * time.Second))
					_, writeErr := conn.Write([]byte("PING"))
					data := make([]byte, 4)
					_, readErr := io.ReadFull(conn, data)
					success = writeErr == nil && readErr == nil && string(data) == "PONG"
					conn.Close()
					if c.Method == 17 || c.Method == 15 && c.Variant == 1 {
						if !success {
							t.Fatalf("compatible receiver control failed: write=%v read=%v data=%q", writeErr, readErr, data)
						}
					}
				}
				listener.Close()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					t.Fatal("receiver endpoint did not stop")
				}
				if err := interceptor.Close(); err != nil {
					t.Fatal(err)
				}
				reports, errs := interceptor.Snapshot()
				if len(errs) != 0 || len(reports) != 1 {
					t.Fatalf("receiver queue errors: %v reports=%+v", errs, reports)
				}
				report := reports[0]
				if len(report.Errors) != 0 || report.InboundVerdictsApplied != 1 || report.Operations != 1 || report.PacketsTransmitted != 0 {
					t.Fatalf("receiver evidence missing or mislabeled: %+v", report)
				}
				if c.Method == 23 && report.ReceiverResetsObserved != 9 {
					t.Fatalf("nine-reset experiment observed %d outbound resets", report.ReceiverResetsObserved)
				}
				t.Logf("application=%t dial=%v local-injections=%d replacements=%d observed-resets=%d", success, dialErr, report.PacketsInjectedLocally, report.PacketsReplacedLocally, report.ReceiverResetsObserved)
			})
		}
	}
}

func TestBrowserTCPReceiverRemoteNamespace(t *testing.T) {
	peer := os.Getenv("MEDODPI_RECEIVER_TEST_PEER")
	if peer == "" {
		t.Skip("opt-in peer in an isolated network namespace")
	}
	for _, c := range []Config{{Method: 14}, {Method: 15}, {Method: 16}, {Method: 17}, {Method: 18}, {Method: 19}, {Method: 23}} {
		t.Run(fmt.Sprint(c.Method), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			interceptor, err := StartBrowserTCPInterceptor(ctx, c)
			if err != nil {
				t.Fatal(err)
			}
			defer interceptor.Close()
			dialer := &net.Dialer{}
			interceptor.ConfigureDialer(dialer)
			conn, dialErr := dialer.DialContext(ctx, "tcp", peer)
			succeeded := false
			if dialErr == nil {
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				_, writeErr := conn.Write([]byte("PING"))
				data := make([]byte, 4)
				_, readErr := io.ReadFull(conn, data)
				succeeded = writeErr == nil && readErr == nil && string(data) == "PING"
				conn.Close()
			}
			if err = interceptor.Close(); err != nil {
				t.Fatal(err)
			}
			reports, errs := interceptor.Snapshot()
			if len(errs) != 0 || len(reports) != 1 || reports[0].InboundVerdictsApplied != 1 {
				t.Fatalf("remote receiver evidence missing: %+v errors=%v", reports, errs)
			}
			if c.Method == 23 && reports[0].ReceiverResetsObserved != 9 {
				t.Fatalf("remote-path induced resets: %+v", reports[0])
			}
			if c.Method == 17 && !succeeded {
				t.Fatal("small-window routed application exchange failed", dialErr)
			}
			t.Logf("application=%t dial=%v injections=%d replacements=%d resets=%d", succeeded, dialErr, reports[0].PacketsInjectedLocally, reports[0].PacketsReplacedLocally, reports[0].ReceiverResetsObserved)
		})
	}
}
