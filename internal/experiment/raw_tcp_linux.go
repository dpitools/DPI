//go:build linux

package experiment

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

func runRawTCPLocal(ctx context.Context, c Config) (*EndpointObservation, *EndpointObservation, error) {
	lifecycle, ok := c.Lifecycle.(RawTCPLifecycle)
	if !ok {
		return nil, nil, fmt.Errorf("raw TCP requires current-connection observation and packet-plan validation")
	}
	// Open capability resources before creating any baseline traffic. This socket
	// is confined to lo and never changes routing, firewall rules or interfaces.
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
	if err != nil {
		return nil, nil, fmt.Errorf("raw TCP capability: %w", err)
	}
	defer unix.Close(fd)
	if err = unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, "lo"); err != nil {
		return nil, nil, err
	}
	if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
		return nil, nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	type receipt struct {
		address string
		data    []byte
		err     error
	}
	receipts := make(chan receipt, 4)
	done := make(chan struct{})
	var workers sync.WaitGroup
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer conn.Close()
				_ = conn.SetDeadline(endpointDeadline(ctx))
				var data []byte
				var readErr error
				if c.Method == 54 {
					reader := bufio.NewReader(io.LimitReader(conn, 65536))
					request, e := http.ReadRequest(reader)
					readErr = e
					if e == nil {
						_ = request.Body.Close()
						_, readErr = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: "+fmt.Sprint(len(localResponse))+"\r\nConnection: close\r\n\r\n"+localResponse)
						data = []byte(request.Method + " " + request.RequestURI + " Host=" + request.Host)
					}
				} else {
					b := make([]byte, 2048)
					for len(data) < 65536 {
						n, e := conn.Read(b)
						data = append(data, b[:n]...)
						if bytes.Contains(data, []byte(localRequest)) || bytes.Contains(data, []byte("\r\n\r\n")) {
							break
						}
						if e != nil {
							readErr = e
							break
						}
					}
					if readErr == nil {
						_, readErr = io.WriteString(conn, localResponse)
					}
				}
				select {
				case receipts <- receipt{conn.RemoteAddr().String(), data, readErr}:
				case <-ctx.Done():
				}
			}()
		}
	}()
	defer func() { _ = listener.Close(); <-done; workers.Wait() }()
	probe := func(candidate bool) (*EndpointObservation, error) {
		out := &EndpointObservation{Implementation: "Linux raw IPv4 TCP / application-owned endpoint", Version: runtime.Version(), Address: listener.Addr().String(), Outcome: "ENDPOINT_REJECTED", ExpectedResponseSHA256: hashBytes([]byte(localResponse))}
		start := time.Now()
		defer func() { out.DurationMS = float64(time.Since(start).Microseconds()) / 1000 }()
		conn, e := (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
		if e != nil {
			return out, e
		}
		defer conn.Close()
		_ = conn.SetDeadline(endpointDeadline(ctx))
		closeOnCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer closeOnCancel()
		request := []byte(localRequest)
		if c.Method == 54 {
			request = []byte("GET /control HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n\r\n")
		}
		var evidence *rawTCPEvidence
		if candidate {
			state, e := lifecycle.ObserveTCP(ctx, conn.LocalAddr().String(), conn.RemoteAddr().String())
			if e != nil {
				return out, e
			}
			plan, e := BuildRawTCPPlan(c, state, conn.LocalAddr().String(), conn.RemoteAddr().String())
			if e != nil {
				return out, e
			}
			if e = lifecycle.ApproveTCP(ctx, plan); e != nil {
				return out, e
			}
			evidence = &rawTCPEvidence{Plan: plan, Generated: len(plan.Packets)}
			out.MethodEvidence = evidence
			for _, raw := range plan.Packets {
				if e = ctx.Err(); e != nil {
					return out, e
				}
				if e = unix.Sendto(fd, raw, 0, &unix.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); e != nil {
					return out, e
				}
				evidence.Transmitted++
				out.WireBytes += len(raw)
				out.WriteChunks++
			}
		}
		// Segmentation methods use the raw sequence ranges as the actual request.
		// Other insertions are followed by an ordinary kernel-owned control write.
		if !candidate || (c.Method != 47 && c.Method != 54) {
			if _, e = conn.Write(request); e != nil {
				out.Error = e.Error()
			}
		}
		var response []byte
		if c.Method == 54 {
			r, e := http.ReadResponse(bufio.NewReader(conn), nil)
			if e == nil {
				response, e = io.ReadAll(io.LimitReader(r.Body, 65536))
				_ = r.Body.Close()
			}
			if e != nil {
				out.Error = e.Error()
			}
		} else {
			response = make([]byte, len(localResponse))
			_, e = io.ReadFull(conn, response)
			if e != nil {
				out.Error = e.Error()
			}
		}
		out.WireResponse = response
		out.ResponseSHA256 = hashBytes(response)
		out.ApplicationSucceeded = e == nil && bytes.Equal(response, []byte(localResponse))
		out.ProtocolAccepted = out.ApplicationSucceeded
		if out.ApplicationSucceeded {
			out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
		}
		// Receipt is attributed to this exact connection, never a prior trial.
		for {
			select {
			case receipt := <-receipts:
				if receipt.address != conn.LocalAddr().String() {
					continue
				}
				if evidence != nil {
					evidence.ServerReadBytes = len(receipt.data)
					evidence.ServerReadSHA256 = hashBytes(receipt.data)
					if receipt.err != nil {
						evidence.ServerReadError = receipt.err.Error()
					}
				}
				return out, nil
			case <-ctx.Done():
				return out, ctx.Err()
			case <-time.After(100 * time.Millisecond):
				return out, nil
			}
		}
	}
	if err = c.beginBaseline(ctx, listener.Addr().String(), "tcp"); err != nil {
		return nil, nil, err
	}
	baseline, err := probe(false)
	if err != nil {
		return baseline, nil, err
	}
	if err = c.beginCandidate(ctx, baseline, listener.Addr().String(), "tcp"); err != nil {
		return baseline, nil, err
	}
	candidate, err := probe(true)
	return baseline, candidate, err
}
