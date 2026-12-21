package experiment

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"medodpi/internal/protocol/dnsengine"
	"net"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// runDNSLocal measures the supplied artifact against one disposable resolver.
// This implementation never delegates DNS resolution outside its loopback socket.
func runDNSLocal(ctx context.Context, c Config, a advancedArtifacts) (*EndpointObservation, *EndpointObservation, error) {
	if e := ctx.Err(); e != nil {
		return nil, nil, e
	}
	transport := c.Transport
	if transport == "" {
		transport = "udp"
	}
	if transport != "udp" && transport != "tcp" {
		return nil, nil, fmt.Errorf("local DNS transport must be udp or tcp")
	}
	var address string
	var closeServer func()
	var stopped <-chan struct{}
	if transport == "udp" {
		listener, e := net.ListenPacket("udp", "127.0.0.1:0")
		if e != nil {
			return nil, nil, e
		}
		address = listener.LocalAddr().String()
		done := make(chan struct{})
		stopped = done
		closeServer = func() { _ = listener.Close() }
		go func() {
			defer close(done)
			buffer := make([]byte, 65535)
			for {
				_ = listener.SetReadDeadline(endpointDeadline(ctx))
				n, peer, e := listener.ReadFrom(buffer)
				if e != nil {
					return
				}
				reply := localDNSReply(buffer[:n])
				if len(reply) > 0 {
					_, _ = listener.WriteTo(reply, peer)
				}
			}
		}()
	} else {
		listener, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			return nil, nil, e
		}
		address = listener.Addr().String()
		done := make(chan struct{})
		stopped = done
		var mu sync.Mutex
		connections := map[net.Conn]struct{}{}
		closing := false
		var workers sync.WaitGroup
		slots := make(chan struct{}, 4)
		closeServer = func() {
			_ = listener.Close()
			mu.Lock()
			closing = true
			for conn := range connections {
				_ = conn.Close()
			}
			mu.Unlock()
		}
		go func() {
			defer close(done)
			defer workers.Wait()
			for {
				conn, e := listener.Accept()
				if e != nil {
					return
				}
				select {
				case slots <- struct{}{}:
				default:
					_ = conn.Close()
					continue
				}
				mu.Lock()
				if closing {
					mu.Unlock()
					_ = conn.Close()
					<-slots
					return
				}
				connections[conn] = struct{}{}
				mu.Unlock()
				workers.Add(1)
				go func() {
					defer workers.Done()
					defer func() { <-slots }()
					defer conn.Close()
					defer func() { mu.Lock(); delete(connections, conn); mu.Unlock() }()
					_ = conn.SetDeadline(endpointDeadline(ctx))
					var size [2]byte
					if _, e := io.ReadFull(conn, size[:]); e != nil {
						return
					}
					n := int(binary.BigEndian.Uint16(size[:]))
					if n < 12 {
						return
					}
					message := make([]byte, n)
					if _, e := io.ReadFull(conn, message); e != nil {
						return
					}
					reply := localDNSReply(message)
					if len(reply) == 0 {
						return
					}
					wire := append([]byte{byte(len(reply) >> 8), byte(len(reply))}, reply...)
					_, _ = io.Copy(conn, strings.NewReader(string(wire)))
				}()
			}
		}()
	}
	stop := context.AfterFunc(ctx, closeServer)
	defer func() { stop(); closeServer(); <-stopped }()
	probe := func(input []byte) *EndpointObservation {
		out := &EndpointObservation{WireInput: append([]byte(nil), input...), WireInputSHA256: hashBytes(input), Implementation: "MedoDPI disposable DNS resolver test service using x/net/dns/dnsmessage", Version: "golang.org/x/net v0.56.0 / " + runtime.Version(), Address: address, Outcome: "ENDPOINT_REJECTED", RequestSHA256: hashBytes(input), InputBytes: len(input), WriteChunks: 1}
		start := time.Now()
		defer func() { out.DurationMS = float64(time.Since(start).Microseconds()) / 1000 }()
		expected, question, e := expectedDNSAnswer(input, transport)
		expectedError := e
		if e == nil {
			out.ExpectedResponseSHA256 = hashBytes(expected)
			out.Method = "DNS A"
			out.RequestTarget = question
			out.Host = question
		}
		if len(input) > 65535 && transport == "udp" || len(input) > 65537 && transport == "tcp" {
			out.Error = "DNS input exceeds transport message bound"
			return out
		}
		conn, e := (&net.Dialer{}).DialContext(ctx, transport, address)
		if e != nil {
			out.Error = e.Error()
			return out
		}
		defer conn.Close()
		cancelRead := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer cancelRead()
		_ = conn.SetDeadline(endpointDeadline(ctx))
		sent, e := conn.Write(input)
		out.WireBytes = sent
		if e != nil || sent != len(input) {
			if e != nil {
				out.Error = e.Error()
			} else {
				out.Error = io.ErrShortWrite.Error()
			}
			return out
		}
		var response []byte
		if transport == "tcp" {
			if tcp, ok := conn.(*net.TCPConn); ok {
				_ = tcp.CloseWrite()
			}
			var size [2]byte
			if _, e = io.ReadFull(conn, size[:]); e != nil {
				out.Error = e.Error()
				return out
			}
			n := int(binary.BigEndian.Uint16(size[:]))
			if n < 12 {
				out.Error = "resolver returned an invalid TCP DNS length"
				return out
			}
			message := make([]byte, n)
			if _, e = io.ReadFull(conn, message); e != nil {
				out.Error = e.Error()
				return out
			}
			response = append(size[:0:0], size[:]...)
			response = append(response, message...)
		} else {
			buffer := make([]byte, 65535)
			n, e := conn.Read(buffer)
			if e != nil {
				out.Error = e.Error()
				return out
			}
			response = append([]byte(nil), buffer[:n]...)
		}
		out.ResponseSHA256 = hashBytes(response)
		out.WireResponse = append([]byte(nil), response...)
		parsed := dnsengine.Analyze(response, "strict", transport)
		if !parsed.Complete {
			out.Error = "resolver response failed shared DNS validation"
			return out
		}
		messages, _ := parsed.Fields["Messages"].([]dnsengine.Message)
		if len(messages) != 1 {
			out.Error = "resolver response contained unexpected message count"
			return out
		}
		message := messages[0]
		requestID, ok := dnsInputID(input, transport)
		out.ProtocolAccepted = ok && message.Header.QR && message.Header.ID == requestID && message.Header.RCode == 0
		if !out.ProtocolAccepted {
			out.Error = fmt.Sprintf("resolver rejected input (response code %d)", message.Header.RCode)
			if expectedError != nil {
				out.Error += "; named resolver parser: " + expectedError.Error()
			}
			return out
		}
		answerCorrect := len(message.Questions) == 1 && len(message.Records) == 1 && message.Questions[0].Name == strings.TrimSuffix(question, ".") && message.Records[0].Type == 1 && message.Records[0].Parsed["Address"] == "127.0.0.1"
		out.ApplicationSucceeded = answerCorrect && out.ExpectedResponseSHA256 != "" && out.ResponseSHA256 == out.ExpectedResponseSHA256
		if out.ApplicationSucceeded {
			out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
		} else {
			out.Outcome = "APPLICATION_REQUEST_FAILED"
			out.Error = "resolver response did not match the independently expected question and A answer"
		}
		return out
	}
	if err := c.beginBaseline(ctx, address, transport); err != nil {
		return nil, nil, err
	}
	baseline := probe(a.Baseline)
	if err := c.beginCandidate(ctx, baseline, address, transport); err != nil {
		return baseline, nil, err
	}
	candidate := probe(a.Input)
	return baseline, candidate, ctx.Err()
}
func dnsPayload(input []byte, transport string) ([]byte, error) {
	if transport == "tcp" {
		if len(input) < 2 {
			return nil, fmt.Errorf("missing DNS TCP prefix")
		}
		n := int(binary.BigEndian.Uint16(input))
		if n != len(input)-2 {
			return nil, fmt.Errorf("local resolver adapter requires one complete TCP DNS message")
		}
		input = input[2:]
	}
	if len(input) < 12 || len(input) > 65535 {
		return nil, fmt.Errorf("DNS message length invalid")
	}
	return input, nil
}
func dnsInputID(input []byte, transport string) (uint16, bool) {
	b, e := dnsPayload(input, transport)
	if e != nil {
		return 0, false
	}
	return binary.BigEndian.Uint16(b), true
}
func parseLocalDNSQuery(input []byte) (dnsmessage.Header, dnsmessage.Question, error) {
	var parser dnsmessage.Parser
	header, e := parser.Start(input)
	if e != nil {
		return header, dnsmessage.Question{}, e
	}
	questions, e := parser.AllQuestions()
	if e != nil {
		return header, dnsmessage.Question{}, e
	}
	if _, e = parser.AllAnswers(); e != nil {
		return header, dnsmessage.Question{}, e
	}
	if _, e = parser.AllAuthorities(); e != nil {
		return header, dnsmessage.Question{}, e
	}
	if _, e = parser.AllAdditionals(); e != nil {
		return header, dnsmessage.Question{}, e
	}
	if header.Response || header.OpCode != 0 || len(questions) != 1 {
		return header, dnsmessage.Question{}, fmt.Errorf("resolver supports one standard query")
	}
	q := questions[0]
	if q.Type != dnsmessage.TypeA || q.Class != dnsmessage.ClassINET {
		return header, q, fmt.Errorf("resolver supports IN A questions only")
	}
	if q.Name.String() != "example.test." && q.Name.String() != "endpoint.test." {
		return header, q, fmt.Errorf("resolver only serves its two fixed .test names")
	}
	return header, q, nil
}
func buildLocalDNSAnswer(header dnsmessage.Header, q dnsmessage.Question) ([]byte, error) {
	builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true, RecursionDesired: header.RecursionDesired})
	if e := builder.StartQuestions(); e != nil {
		return nil, e
	}
	if e := builder.Question(q); e != nil {
		return nil, e
	}
	if e := builder.StartAnswers(); e != nil {
		return nil, e
	}
	if e := builder.AResource(dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 30}, dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}); e != nil {
		return nil, e
	}
	return builder.Finish()
}
func localDNSReply(input []byte) []byte {
	header, q, e := parseLocalDNSQuery(input)
	if e == nil {
		reply, err := buildLocalDNSAnswer(header, q)
		if err == nil {
			return reply
		}
	}
	if len(input) < 12 {
		return nil
	}
	builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: binary.BigEndian.Uint16(input), Response: true, RCode: dnsmessage.RCodeFormatError})
	reply, _ := builder.Finish()
	return reply
}
func expectedDNSAnswer(input []byte, transport string) ([]byte, string, error) {
	payload, e := dnsPayload(input, transport)
	if e != nil {
		return nil, "", e
	}
	header, q, e := parseLocalDNSQuery(payload)
	if e != nil {
		return nil, "", e
	}
	reply, e := buildLocalDNSAnswer(header, q)
	if e != nil {
		return nil, "", e
	}
	if transport == "tcp" {
		reply = append([]byte{byte(len(reply) >> 8), byte(len(reply))}, reply...)
	}
	return reply, q.Name.String(), nil
}
