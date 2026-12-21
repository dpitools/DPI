//go:build linux

package experiment

import (
	"bytes"
	"context"
	"fmt"
	"github.com/google/nftables"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"medodpi/internal/packet"
)

func TestBrowserTCPInterceptorOwnedLoopback(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	interceptor, err := StartBrowserTCPInterceptor(ctx, Config{Method: 47, Variant: 1, SegmentSize: 7})
	if err != nil {
		t.Skipf("NFQUEUE integration unavailable: %v", err)
	}
	defer interceptor.Close()
	// An ordinary application socket to the same endpoint must bypass the queue.
	unmarked, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := listener.Accept()
	if err != nil {
		unmarked.Close()
		t.Fatal(err)
	}
	_, err = unmarked.Write([]byte("unmarked-control"))
	if err != nil {
		t.Fatal(err)
	}
	peer.SetReadDeadline(time.Now().Add(time.Second))
	control := make([]byte, len("unmarked-control"))
	if _, err = io.ReadFull(peer, control); err != nil {
		t.Fatal(err)
	}
	unmarked.Close()
	peer.Close()
	if reports, _ := interceptor.Snapshot(); len(reports) != 0 {
		t.Fatalf("unmarked application socket was intercepted: %+v", reports)
	}
	payload := []byte("owned-loopback-browser-adapter-payload")
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		data := make([]byte, len(payload))
		_, err = io.ReadFull(conn, data)
		if err == nil && !bytes.Equal(data, payload) {
			err = io.ErrUnexpectedEOF
		}
		done <- err
	}()
	dialer := &net.Dialer{}
	interceptor.ConfigureDialer(dialer)
	conn, err := dialer.DialContext(ctx, "tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = conn.Write(payload)
	if err != nil {
		conn.Close()
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err = interceptor.Close(); err != nil {
		t.Fatal(err)
	}
	reports, errs := interceptor.Snapshot()
	if len(errs) > 0 {
		t.Fatalf("interceptor errors: %v", errs)
	}
	operations, sent := 0, 0
	for _, r := range reports {
		operations += r.Operations
		sent += r.PacketsTransmitted
		if len(r.Errors) > 0 {
			t.Fatal(r.Errors)
		}
	}
	if operations < 1 || sent < 2 {
		t.Fatalf("adapter did not transmit split packets: %+v", reports)
	}
	tables, err := (&nftables.Conn{}).ListTablesOfFamily(nftables.TableFamilyINet)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if table.Name == interceptor.table {
			t.Fatal("interceptor table leaked")
		}
	}
}

func TestBrowserTCPInterceptorsDeliverRealPayload(t *testing.T) {
	for _, c := range []Config{
		{Method: 6, Variant: 1},
		{Method: 9, Variant: 0},
		{Method: 10, Variant: 0},
		{Method: 20, Variant: 0},
		{Method: 21, Variant: 0},
		{Method: 22, Variant: 0},
		{Method: 35, Variant: 0},
		{Method: 36, Variant: 1},
		{Method: 47, Variant: 2, SegmentSize: 7},
		{Method: 48, Variant: 1},
		{Method: 48, Variant: 2},
		{Method: 49, Variant: 1},
		{Method: 49, Variant: 2},
		{Method: 49, Variant: 3},
		{Method: 49, Variant: 5},
		{Method: 55, Variant: 1},
		{Method: 56, Variant: 0},
		{Method: 57, Variant: 4},
	} {
		t.Run(fmt.Sprintf("%d/%d", c.Method, c.Variant), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			interceptor, err := StartBrowserTCPInterceptor(ctx, c)
			if err != nil {
				t.Skipf("NFQUEUE integration unavailable: %v", err)
			}
			defer interceptor.Close()
			address := "127.0.0.1:0"
			if interceptor.Network() == "tcp6" {
				address = "[::1]:0"
			}
			listener, err := net.Listen(interceptor.Network(), address)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			payload := []byte("actual browser payload across a real kernel TCP connection")
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				got := make([]byte, len(payload))
				_, err = io.ReadFull(conn, got)
				if err == nil && !bytes.Equal(got, payload) {
					err = fmt.Errorf("received different application bytes: %q", got)
				}
				if err == nil {
					_, err = conn.Write([]byte("OK"))
				}
				done <- err
			}()
			dialer := &net.Dialer{}
			interceptor.ConfigureDialer(dialer)
			conn, err := dialer.DialContext(ctx, interceptor.Network(), listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(2 * time.Second))
			if _, err = conn.Write(payload); err != nil {
				t.Fatal(err)
			}
			response := make([]byte, 2)
			if _, err = io.ReadFull(conn, response); err != nil {
				reports, errs := interceptor.Snapshot()
				t.Fatalf("application response: %v; reports=%+v errors=%v", err, reports, errs)
			}
			if err = <-done; err != nil {
				t.Fatal(err)
			}
			if socket, ok := conn.(*net.TCPConn); ok {
				raw, err := socket.SyscallConn()
				if err != nil {
					t.Fatal(err)
				}
				var info *unix.TCPInfo
				var socketErr error
				if err = raw.Control(func(fd uintptr) { info, socketErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO) }); err != nil || socketErr != nil {
					t.Fatalf("read TCP delivery evidence: %v / %v", err, socketErr)
				}
				t.Logf("kernel retransmissions: %d", info.Total_retrans)
			}
			conn.Close()
			if err = interceptor.Close(); err != nil {
				t.Fatal(err)
			}
			reports, errs := interceptor.Snapshot()
			if len(errs) != 0 {
				t.Fatal(errs)
			}
			operations := 0
			for _, report := range reports {
				operations += report.Operations
				if len(report.Errors) != 0 {
					t.Fatal(report.Errors)
				}
			}
			if operations == 0 {
				t.Fatalf("no TCP method operation executed: %+v", reports)
			}
		})
	}
}

func TestSplitOversizedIPv4TCPPreservesCorruptedChecksum(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 2000)
	raw := browserTCPFixture(t, 1000, 2000, "PA", payload)
	ihl := int(raw[0]&0x0f) * 4
	raw[ihl+16] ^= 1
	segments, err := splitOversizedIPv4TCP(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) < 2 {
		t.Fatalf("expected >= 2 segments for 2000B payload, got %d", len(segments))
	}
	for idx, seg := range segments {
		segIHL := int(seg[0]&0x0f) * 4
		if packet.TCPChecksum(net.IP(seg[12:16]), net.IP(seg[16:20]), seg[segIHL:]) == 0 {
			t.Fatalf("segment %d had corrupted TCP checksum silently repaired", idx)
		}
	}
}
