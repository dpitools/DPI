package experiment

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"medodpi/internal/protocol/httpengine"
	"net"
	"net/http"
	"runtime"
	"sync"
	"time"
)

// runHTTP2Local submits the artifact to Go's actual h2c server. The transport
// receiver below only reads/writes frames; shared httpengine validates semantics.
func runHTTP2Local(ctx context.Context, c Config, a advancedArtifacts) (*EndpointObservation, *EndpointObservation, error) {
	if e := ctx.Err(); e != nil {
		return nil, nil, e
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return nil, nil, e
	}
	observations := make(chan [3]string, 8)
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Protocols: protocols, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, ErrorLog: log.New(io.Discard, "", 0), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			http.Error(w, "HTTP/2 required", http.StatusHTTPVersionNotSupported)
			return
		}
		body, e := io.ReadAll(io.LimitReader(r.Body, 65537))
		if e != nil || len(body) > 65536 {
			http.Error(w, "Invalid controlled body", 400)
			return
		}
		select {
		case observations <- [3]string{r.Method, r.RequestURI, r.Host}:
		default:
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, localResponse)
	})}
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(listener) }()
	var closeOnce sync.Once
	closeServer := func() { closeOnce.Do(func() { _ = srv.Close(); _ = listener.Close() }) }
	stop := context.AfterFunc(ctx, closeServer)
	defer func() { stop(); closeServer(); <-done }()
	probe := func(input []byte) *EndpointObservation {
		out := &EndpointObservation{WireInput: append([]byte(nil), input...), WireInputSHA256: hashBytes(input), Implementation: "Go net/http disposable h2c server (UnencryptedHTTP2)", Version: runtime.Version(), Address: listener.Addr().String(), Outcome: "ENDPOINT_REJECTED", RequestSHA256: hashBytes(input), ExpectedResponseSHA256: hashBytes([]byte(localResponse)), InputBytes: len(input), WriteChunks: 1}
		start := time.Now()
		defer func() { out.DurationMS = float64(time.Since(start).Microseconds()) / 1000 }()
		if len(input) > 1<<20 {
			out.Error = "HTTP/2 input exceeds 1 MiB"
			return out
		}
		conn, e := (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
		if e != nil {
			out.Error = e.Error()
			return out
		}
		defer conn.Close()
		cancelRead := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer cancelRead()
		_ = conn.SetDeadline(endpointDeadline(ctx))
		n, e := io.Copy(conn, bytes.NewReader(input))
		out.WireBytes = int(n)
		if e != nil {
			out.Error = e.Error()
			return out
		}
		targetStream := uint32(1)
		request := httpengine.Analyze(input, "strict")
		if frames, ok := request.Fields["Frames"].([]httpengine.H2Frame); ok {
			for _, frame := range frames {
				if frame.Type == "HEADERS" {
					targetStream = frame.StreamID
					break
				}
			}
		}
		responseWire := []byte{}
		responseBody := []byte{}
		settingsSeen := false
		for frames := 0; frames < 256; frames++ {
			var header [9]byte
			if _, e = io.ReadFull(conn, header[:]); e != nil {
				out.Error = e.Error()
				return out
			}
			size := int(header[0])<<16 | int(header[1])<<8 | int(header[2])
			if size > 65536 || len(responseWire)+size+9 > 1<<20 {
				out.Error = "controlled h2c response exceeded frame/stream bound"
				return out
			}
			payload := make([]byte, size)
			if _, e = io.ReadFull(conn, payload); e != nil {
				out.Error = e.Error()
				return out
			}
			responseWire = append(responseWire, header[:]...)
			responseWire = append(responseWire, payload...)
			kind, flags := header[3], header[4]
			stream := binary.BigEndian.Uint32(header[5:]) & 0x7fffffff
			if kind == 4 && flags&1 == 0 && stream == 0 {
				settingsSeen = true
				ack := []byte{0, 0, 0, 4, 1, 0, 0, 0, 0}
				n, e = io.Copy(conn, bytes.NewReader(ack))
				out.WireBytes += int(n)
				out.WriteChunks++
				if e != nil {
					out.Error = e.Error()
					return out
				}
			}
			if kind == 7 {
				out.Error = "h2c endpoint sent GOAWAY before a completed application response"
				return out
			}
			if kind == 3 && stream == targetStream {
				out.Error = "h2c endpoint reset the request stream"
				return out
			}
			if kind == 0 && stream == targetStream {
				body := payload
				if flags&8 != 0 {
					if len(body) < 1 || int(body[0]) >= len(body) {
						out.Error = "invalid response DATA padding"
						return out
					}
					body = body[1 : len(body)-int(body[0])]
				}
				if len(responseBody)+len(body) > 65536 {
					out.Error = "controlled h2c application body exceeded bound"
					return out
				}
				responseBody = append(responseBody, body...)
			}
			if (kind == 0 || kind == 1) && stream == targetStream && flags&1 != 0 {
				// The shared engine reconstructs HPACK and validates the server's frames.
				wire := append([]byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"), responseWire...)
				parsed := httpengine.Analyze(wire, "strict")
				if !parsed.Complete {
					out.Error = "h2c response failed shared HTTP/2 validation"
					return out
				}
				status := ""
				if list, ok := parsed.Fields["Frames"].([]httpengine.H2Frame); ok {
					for _, f := range list {
						if f.StreamID != targetStream {
							continue
						}
						if headers, ok := f.Fields["Headers"].([]httpengine.Header); ok {
							for _, h := range headers {
								if h.Name == ":status" {
									status = h.Value
								}
							}
						}
					}
				}
				out.ResponseSHA256 = hashBytes(responseBody)
				out.ProtocolAccepted = settingsSeen && status == "200"
				out.HandshakeComplete = settingsSeen && out.ProtocolAccepted
				out.ApplicationSucceeded = out.ProtocolAccepted && out.ResponseSHA256 == out.ExpectedResponseSHA256
				if out.ApplicationSucceeded {
					out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
				} else if out.ProtocolAccepted {
					out.Outcome = "APPLICATION_REQUEST_FAILED"
				} else {
					out.Error = fmt.Sprintf("h2c endpoint status %q", status)
				}
				select {
				case observation := <-observations:
					out.Method = observation[0]
					out.RequestTarget = observation[1]
					out.Host = observation[2]
				default:
				}
				return out
			}
		}
		out.Error = "controlled h2c response exceeded frame count bound"
		return out
	}
	baselineInput, e := httpengine.Case(27, 0)
	if e != nil {
		return nil, nil, e
	}
	if err := c.beginBaseline(ctx, listener.Addr().String(), "tcp"); err != nil {
		return nil, nil, err
	}
	baseline := probe(baselineInput)
	if err := c.beginCandidate(ctx, baseline, listener.Addr().String(), "tcp"); err != nil {
		return baseline, nil, err
	}
	candidate := probe(a.Input)
	return baseline, candidate, ctx.Err()
}
