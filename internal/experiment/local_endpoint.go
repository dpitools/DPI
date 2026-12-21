package experiment

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"medodpi/internal/packet"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const localRequest = "MEDODPI_CONTROLLED_ENDPOINT_REQUEST"
const localResponse = "MEDODPI_CONTROLLED_ENDPOINT_OK"

func hashBytes(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func endpointDeadline(ctx context.Context) time.Time {
	d := time.Now().Add(3 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(d) {
		return deadline
	}
	return d
}
func runLocalEndpoint(ctx context.Context, c Config, a advancedArtifacts) (*EndpointObservation, *EndpointObservation, error) {
	if c.Method >= 31 && c.Method <= 34 || c.Method == 45 || c.Method == 46 {
		return runQUICCaseLocal(ctx, c)
	}
	if c.Method == 41 {
		return runRecognitionLocal(ctx, c, a)
	}
	if c.Method >= 55 && c.Method <= 57 {
		return runLinuxTCPResearchLocal(ctx, c)
	}
	if c.Method == 54 && a.Protocol == "HTTP-STREAM" {
		return reconstructedHTTP(ctx, c, a)
	}
	if c.Method == 27 {
		return runHTTP2Local(ctx, c, a)
	}
	if c.Method == 29 || c.Method == 30 || c.Method == 43 || c.Method == 44 {
		return runDNSLocal(ctx, c, a)
	}
	if (c.Method >= 37 && c.Method <= 40) || (c.Method >= 51 && c.Method <= 53) {
		return runTLSLocal(ctx, c)
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return nil, nil, e
	}
	observations := make(chan [3]string, 8)
	srv := &http.Server{ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "Invalid controlled request", 400)
			return
		}
		select {
		case observations <- [3]string{r.Method, r.RequestURI, r.Host}:
		default:
		}
		w.Header().Set("Connection", "close")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, localResponse)
	})}
	srv.SetKeepAlivesEnabled(false)
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(listener) }()
	defer func() { _ = srv.Close(); <-done }()
	probe := func(input []byte) *EndpointObservation {
		out := &EndpointObservation{WireInput: append([]byte(nil), input...), WireInputSHA256: hashBytes(input), Implementation: "Go net/http disposable loopback server", Version: runtime.Version(), Address: listener.Addr().String(), RequestSHA256: hashBytes(input), ExpectedResponseSHA256: hashBytes([]byte(localResponse)), Outcome: "ENDPOINT_REJECTED", InputBytes: len(input), WireBytes: len(input), WriteChunks: 1}
		start := time.Now()
		defer func() { out.DurationMS = float64(time.Since(start).Microseconds()) / 1000 }()
		conn, e := (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
		if e != nil {
			out.Error = e.Error()
			return out
		}
		defer conn.Close()
		_ = conn.SetDeadline(endpointDeadline(ctx))
		out.WriteChunks = 0
		for remaining := input; len(remaining) > 0; {
			n := len(remaining)
			if c.SegmentSize > 0 {
				n = min(n, c.SegmentSize)
			}
			sent, err := conn.Write(remaining[:n])
			out.WriteChunks++
			if err != nil || sent == 0 {
				out.Error = "controlled request write failed"
				return out
			}
			remaining = remaining[sent:]
		}
		response, e := http.ReadResponse(bufio.NewReader(conn), nil)
		if e != nil {
			out.Error = e.Error()
			return out
		}
		defer response.Body.Close()
		body, e := io.ReadAll(io.LimitReader(response.Body, 65537))
		if e != nil || len(body) > 65536 {
			out.Error = "controlled response exceeded bound or failed"
			return out
		}
		out.ResponseSHA256 = hashBytes(body)
		out.ProtocolAccepted = response.StatusCode >= 200 && response.StatusCode < 300
		out.ApplicationSucceeded = out.ProtocolAccepted && out.ResponseSHA256 == out.ExpectedResponseSHA256
		if out.ApplicationSucceeded {
			out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
		} else if out.ProtocolAccepted {
			out.Outcome = "APPLICATION_REQUEST_FAILED"
		}
		select {
		case v := <-observations:
			out.Method = v[0]
			out.RequestTarget = v[1]
			out.Host = v[2]
		default:
		}
		return out
	}
	if err := c.beginBaseline(ctx, listener.Addr().String(), "tcp"); err != nil {
		return nil, nil, err
	}
	baseline := probe(a.Baseline)
	if err := c.beginCandidate(ctx, baseline, listener.Addr().String(), "tcp"); err != nil {
		return baseline, nil, err
	}
	candidate := probe(a.Input)
	return baseline, candidate, nil
}

type traceConn struct {
	net.Conn
	config       Config
	first        bool
	trace        []byte
	chunks, wire int
	chainSteps   []ChainObservation
}

func (t *traceConn) Write(input []byte) (int, error) {
	data := input
	split := 0
	if !t.first && len(input) >= 5 && input[0] == 22 {
		t.first = true
		n := int(input[3])<<8 | int(input[4])
		if n+5 > len(input) {
			return 0, fmt.Errorf("ClientHello write is incomplete")
		}
		hello := input[5 : 5+n]
		if len(t.config.Chain) > 0 {
			changed, steps, err := ComposeTLSChain(t.config.Chain, input[:5+n])
			if err != nil {
				return 0, err
			}
			t.chainSteps = steps
			data = append(changed, input[5+n:]...)
		} else {
			switch t.config.Method {
			case 51:
				data = append(injectTLSRecords(hello, t.config.Variant), input[5+n:]...)
			case 52:
				data = append(manipulateTLSFraming(hello, t.config.Variant), input[5+n:]...)
			case 53:
				changed, err := mutateLiveSNI(hello, t.config.Variant)
				if err != nil {
					return 0, err
				}
				data = append(tlsRecords(changed, 0, false), input[5+n:]...)
			case 37:
				switch t.config.Variant {
				case 0:
					split = 2
				case 1:
					data = append(tlsRecords(hello, 2, false), input[5+n:]...)
				case 2: // Unfragmented control.
				case 3:
					data = append(tlsRecords(hello, 1, false), input[5+n:]...)
				}
			case 38:
				records := tlsRecords(hello, min(16, len(hello)), t.config.Variant == 0)
				if t.config.Variant == 2 {
					for pos := 0; pos+5 <= len(records); {
						records[pos+2] = 1
						size := int(records[pos+3])<<8 | int(records[pos+4])
						pos += 5 + size
					}
				}
				data = append(records, input[5+n:]...)
			case 39:
				if len(hello) < 4 {
					return 0, fmt.Errorf("missing ClientHello handshake")
				}
				parsed, e := packet.ParseClientHello(hello[4:], 4)
				if e != nil {
					return 0, e
				}
				at := 0
				for _, f := range parsed.Fields {
					if f.Name == "Visible SNI" {
						at = f.Offset + max(1, f.Length/2)
						if t.config.Variant == 1 {
							at = f.Offset
						}
						if t.config.Variant == 2 {
							at = f.Offset + f.Length
						}
						break
					}
				}
				if at == 0 {
					return 0, fmt.Errorf("actual ClientHello has no visible SNI")
				}
				if t.config.Variant == 3 {
					at = 0
				}
				data = append(tlsRecords(hello, at, false), input[5+n:]...)
			}
		}
	}
	if len(t.trace)+len(data) <= 256*1024 {
		t.trace = append(t.trace, data...)
	}
	if split == 0 && t.config.SegmentSize > 0 && !(t.config.Method == 37 && t.config.Variant == 2) {
		split = t.config.SegmentSize
	}
	remaining := data
	for len(remaining) > 0 {
		n := len(remaining)
		if split > 0 {
			n = min(n, split)
		}
		sent, e := t.Conn.Write(remaining[:n])
		t.chunks++
		t.wire += sent
		if e != nil {
			return 0, e
		}
		if sent == 0 {
			return 0, io.ErrShortWrite
		}
		remaining = remaining[sent:]
	}
	return len(input), nil
}
func disposableCertificate() (tls.Certificate, *x509.CertPool, error) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return tls.Certificate{}, nil, e
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "MedoDPI disposable endpoint"}, DNSNames: []string{"example.test"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if e != nil {
		return tls.Certificate{}, nil, e
	}
	certificate, e := x509.ParseCertificate(der)
	if e != nil {
		return tls.Certificate{}, nil, e
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	return cert, roots, nil
}
func runTLSLocal(ctx context.Context, c Config) (*EndpointObservation, *EndpointObservation, error) {
	cert, roots, e := disposableCertificate()
	if e != nil {
		return nil, nil, e
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return nil, nil, e
	}
	serverConfig := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"medodpi"}}
	done := make(chan struct{})
	var workers sync.WaitGroup
	go func() {
		defer close(done)
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer conn.Close()
				_ = conn.SetDeadline(endpointDeadline(ctx))
				secure := tls.Server(conn, serverConfig)
				if secure.HandshakeContext(ctx) != nil {
					return
				}
				request := make([]byte, len(localRequest))
				if _, e := io.ReadFull(secure, request); e != nil || string(request) != localRequest {
					return
				}
				_, _ = io.WriteString(secure, localResponse)
			}()
		}
	}()
	defer func() { _ = listener.Close(); <-done; workers.Wait() }()
	probe := func(candidate bool) *EndpointObservation {
		out := &EndpointObservation{Implementation: "Go crypto/tls disposable loopback endpoint", Version: runtime.Version(), Address: listener.Addr().String(), Outcome: "ENDPOINT_REJECTED", ExpectedResponseSHA256: hashBytes([]byte(localResponse)), RequestSHA256: hashBytes([]byte(localRequest))}
		start := time.Now()
		defer func() { out.DurationMS = float64(time.Since(start).Microseconds()) / 1000 }()
		conn, e := (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
		if e != nil {
			out.Error = e.Error()
			return out
		}
		defer conn.Close()
		_ = conn.SetDeadline(endpointDeadline(ctx))
		mode := c
		if !candidate {
			mode.Method = 0
			mode.Chain = nil
		}
		traced := &traceConn{Conn: conn, config: mode}
		clientConfig := &tls.Config{RootCAs: roots, ServerName: "example.test", MinVersion: tls.VersionTLS12, NextProtos: []string{"medodpi"}}
		if candidate && c.Method == 40 {
			size := c.Padding
			if size == 0 {
				size = 4096 * (c.Variant + 1)
			}
			for written, i := 0, 0; written < size; i++ {
				s := "mdpi-" + strconv.Itoa(i) + "-" + strings.Repeat("x", 112)
				clientConfig.NextProtos = append(clientConfig.NextProtos, s)
				written += len(s) + 1
			}
		}
		secure := tls.Client(traced, clientConfig)
		defer func() {
			if candidate && len(c.Chain) > 0 {
				out.MethodEvidence = &ChainResult{Client: conn.LocalAddr().String(), Server: conn.RemoteAddr().String(), Steps: traced.chainSteps}
			}
			out.WireInput = append([]byte(nil), traced.trace...)
			out.WireInputSHA256 = hashBytes(out.WireInput)
			out.WireBytes = traced.wire
			out.WriteChunks = traced.chunks
		}()
		e = secure.HandshakeContext(ctx)
		report := packet.AnalyzeTLS(traced.trace, 0)
		out.TLS = &report
		out.InputBytes = len(traced.trace)
		out.WireBytes = traced.wire
		out.WriteChunks = traced.chunks
		if e != nil {
			out.Error = e.Error()
			return out
		}
		out.HandshakeComplete = true
		out.Version += fmt.Sprintf(" / negotiated TLS 0x%04x", secure.ConnectionState().Version)
		out.ProtocolAccepted = true
		if _, e = io.WriteString(secure, localRequest); e != nil {
			out.Error = e.Error()
			out.Outcome = "APPLICATION_REQUEST_FAILED"
			return out
		}
		response := make([]byte, len(localResponse))
		if _, e = io.ReadFull(secure, response); e != nil {
			out.Error = e.Error()
			out.Outcome = "APPLICATION_REQUEST_FAILED"
			return out
		}
		out.ResponseSHA256 = hashBytes(response)
		out.ApplicationSucceeded = out.ResponseSHA256 == out.ExpectedResponseSHA256
		if out.ApplicationSucceeded {
			out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
		} else {
			out.Outcome = "APPLICATION_REQUEST_FAILED"
		}
		return out
	}
	if err := c.beginBaseline(ctx, listener.Addr().String(), "tcp"); err != nil {
		return nil, nil, err
	}
	baseline := probe(false)
	if err := c.beginCandidate(ctx, baseline, listener.Addr().String(), "tcp"); err != nil {
		return baseline, nil, err
	}
	candidate := probe(true)
	return baseline, candidate, nil
}
