package experiment

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"medodpi/internal/packet"
	"net"
	"testing"
	"time"
)

func actualBrowserLikeHello(t *testing.T) []byte {
	t.Helper()
	client, peer := net.Pipe()
	defer peer.Close()
	defer client.Close()
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	done := make(chan struct{})
	go func() {
		defer close(done)
		secure := tls.Client(client, &tls.Config{ServerName: "example.test", MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}})
		_ = secure.HandshakeContext(context.Background())
	}()
	header := make([]byte, 5)
	if _, err := io.ReadFull(peer, header); err != nil {
		t.Fatal(err)
	}
	n := int(binary.BigEndian.Uint16(header[3:]))
	original := make([]byte, 5+n)
	copy(original, header)
	if _, err := io.ReadFull(peer, original[5:]); err != nil {
		t.Fatal(err)
	}
	_ = peer.Close()
	<-done
	return original
}

func reconstructedBrowserHello(t *testing.T, wire []byte) []byte {
	t.Helper()
	var hello []byte
	for pos := 0; pos < len(wire); {
		if pos+5 > len(wire) {
			t.Fatal("incomplete TLS record")
		}
		n := int(binary.BigEndian.Uint16(wire[pos+3:]))
		if pos+5+n > len(wire) {
			t.Fatal("TLS record exceeds bytes")
		}
		if wire[pos] == 22 {
			hello = append(hello, wire[pos+5:pos+5+n]...)
		}
		pos += 5 + n
	}
	return hello
}

func TestBrowserExtendedTLSUsesActualHandshakeForEveryVariant(t *testing.T) {
	original := actualBrowserLikeHello(t)
	for _, m := range []struct{ id, variants int }{{40, 11}, {51, 8}, {52, 11}, {53, 14}} {
		for v := 0; v < m.variants; v++ {
			c := Config{Method: m.id, Variant: v}
			p, err := CalculateBrowserTLS(c, original)
			if err != nil {
				t.Fatalf("%d/%d: %v", m.id, v, err)
			}
			if err = ValidateBrowserTLS(c, p); err != nil {
				t.Fatalf("%d/%d: %v", m.id, v, err)
			}
			if !bytes.Equal(p.Original, original) || p.Detail == "" {
				t.Fatalf("%d/%d lost actual browser input or semantics", m.id, v)
			}
			p.Candidate[len(p.Candidate)-1] ^= 1
			p.CandidateSHA256 = hashBytes(p.Candidate)
			if ValidateBrowserTLS(c, p) == nil {
				t.Fatalf("%d/%d accepted changed candidate with updated digest", m.id, v)
			}
		}
	}
}

func TestBrowserPaddingPreservesActualKeyMaterialAndSegmentsLargeHello(t *testing.T) {
	original := actualBrowserLikeHello(t)
	originalHello, err := packet.ParseClientHello(original[9:], 4)
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Method: 40, Variant: 10, Padding: 50000}
	p, err := CalculateBrowserTLS(c, original)
	if err != nil {
		t.Fatal(err)
	}
	hello := reconstructedBrowserHello(t, p.Candidate)
	changed, err := packet.ParseClientHello(hello[4:], 4)
	if err != nil || changed.PaddingLength != 50000 {
		t.Fatalf("padding not structurally valid: %v / %d", err, changed.PaddingLength)
	}
	for _, n := range p.RecordLengths {
		if n < 1 || n > 16384 {
			t.Fatal("large padded hello exceeded TLS plaintext record bound")
		}
	}
	for _, old := range originalHello.Extensions {
		if old.Type == 21 {
			continue
		}
		found := false
		for _, current := range changed.Extensions {
			if old.Type == current.Type {
				found = bytes.Equal(original[5+old.Offset:5+old.Offset+old.Length], hello[current.Offset:current.Offset+current.Length])
			}
		}
		if !found {
			t.Fatalf("original extension %d was altered", old.Type)
		}
	}
	if !p.Diagnostic || p.HandshakeTranscriptPreserved {
		t.Fatal("padding rewrite was advertised as authenticated browsing")
	}
}

func TestBrowserSNIChangesPreserveUnrelatedActualExtensions(t *testing.T) {
	original := actualBrowserLikeHello(t)
	parsed, err := packet.ParseClientHello(original[9:], 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13} {
		c := Config{Method: 53, Variant: v}
		p, err := CalculateBrowserTLS(c, original)
		if err != nil {
			t.Fatal(err)
		}
		hello := reconstructedBrowserHello(t, p.Candidate)
		if !bytes.Equal(original[9:43], hello[4:38]) {
			t.Fatal("browser random/version was replaced with fixture bytes")
		}
		for _, e := range parsed.Extensions {
			if e.Type != 0 && !bytes.Contains(hello, original[5+e.Offset:5+e.Offset+e.Length]) {
				t.Fatalf("SNI variant %d replaced unrelated extension %d", v, e.Type)
			}
		}
		if !p.Diagnostic || p.HandshakeTranscriptPreserved {
			t.Fatal("SNI rewrite was advertised as authenticated browsing")
		}
	}
}

func TestBrowserTLSNewFragmentationPreservesHandshake(t *testing.T) {
	original := actualBrowserLikeHello(t)
	c := Config{Method: 52, Variant: 7}
	p, err := CalculateBrowserTLS(c, original)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reconstructedBrowserHello(t, p.Candidate), original[5:]) || p.Diagnostic || !p.HandshakeTranscriptPreserved {
		t.Fatal("record fragmentation changed browser handshake or was mislabeled")
	}
	p.Diagnostic = true
	if ValidateBrowserTLS(c, p) == nil {
		t.Fatal("incorrect execution semantics accepted")
	}
}

func TestBrowserExtendedTLSRejectsOutOfRangeVariants(t *testing.T) {
	for _, c := range []Config{{Method: 40, Variant: 11}, {Method: 40, Padding: 60001}, {Method: 51, Variant: 8}, {Method: 52, Variant: 11}, {Method: 53, Variant: 14}} {
		if missing, handled := BrowserExtendedTLSRequirements(c); !handled || len(missing) == 0 {
			t.Fatalf("invalid browser TLS configuration accepted: %+v", c)
		}
	}
}

func TestBrowserTLSControlsPreserveOriginalRecordVersion(t *testing.T) {
	original := actualBrowserLikeHello(t)
	original[1], original[2] = 3, 1
	for _, method := range []int{51, 52, 53} {
		c := Config{Method: method, Variant: 0}
		p, err := CalculateBrowserTLS(c, original)
		if err != nil || !bytes.Equal(p.Candidate, original) {
			t.Fatalf("method %d control changed actual ClientHello record: %v", method, err)
		}
		if err := ValidateBrowserTLS(c, p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBrowserTLSExtensionMutationNeedsActualExtensions(t *testing.T) {
	original := actualBrowserLikeHello(t)
	_, at, err := browserHelloExtensions(original[5:])
	if err != nil {
		t.Fatal(err)
	}
	hello := append([]byte(nil), original[5:5+at]...)
	n := len(hello) - 4
	hello[1], hello[2], hello[3] = byte(n>>16), byte(n>>8), byte(n)
	withoutExtensions := browserHandshakeRecords(hello, original[1:3], 0)
	if _, err := CalculateBrowserTLS(Config{Method: 52, Variant: 8}, withoutExtensions); err == nil {
		t.Fatal("absent extension vector was reported as mutated")
	}
	if _, err := CalculateBrowserTLS(Config{Method: 40}, withoutExtensions); err != nil {
		t.Fatalf("padding could not add an extension vector: %v", err)
	}
}

func TestBrowserTLSRejectsMalformedOriginalHelloAndOversizedRecord(t *testing.T) {
	original := actualBrowserLikeHello(t)
	oversizedHello, err := packet.BuildClientHello("example.test", 17000)
	if err != nil {
		t.Fatal(err)
	}
	oversized := append([]byte{22, 3, 3, byte(len(oversizedHello) >> 8), byte(len(oversizedHello))}, oversizedHello...)
	invalidVersion := append([]byte(nil), original...)
	invalidVersion[1] = 255
	for _, invalid := range [][]byte{{22, 3, 3, 0, 4, 1, 0, 0, 0}, oversized, invalidVersion} {
		for _, c := range []Config{{Method: 39}, {Method: 40}, {Method: 51}, {Method: 52}, {Method: 53}} {
			if _, err := CalculateBrowserTLS(c, invalid); err == nil {
				t.Fatalf("method %d accepted malformed browser input", c.Method)
			}
			candidate := append([]byte(nil), invalid...)
			diagnostic, preserved, detail := BrowserTLSOperation(c)
			plan := BrowserTLSPlan{Method: c.Method, Variant: c.Variant, Original: invalid, Candidate: candidate, OriginalSHA256: hashBytes(invalid), CandidateSHA256: hashBytes(candidate), RecordLengths: browserRecordLengths(candidate), Diagnostic: diagnostic, HandshakeTranscriptPreserved: preserved, Detail: detail}
			if ValidateBrowserTLS(c, plan) == nil {
				t.Fatalf("method %d validator accepted malformed original input", c.Method)
			}
		}
	}
}

func TestBrowserTLSPaddingAndSNIOrderKeepResumptionExtensionLast(t *testing.T) {
	hello := ClientHelloFixture(nil)
	parsed, at, err := browserHelloExtensions(hello)
	if err != nil {
		t.Fatal(err)
	}
	sni := append([]byte(nil), hello[parsed.Extensions[0].Offset:parsed.Extensions[0].Offset+parsed.Extensions[0].Length]...)
	padding := []byte{0, 21, 0, 1, 0}
	psk := []byte{0, 41, 0, 4, 0, 0, 0, 0}
	for _, extensions := range [][]byte{append(append(append([]byte(nil), sni...), padding...), psk...), append(append(append([]byte(nil), padding...), sni...), psk...), append(append([]byte(nil), sni...), psk...)} {
		input, err := replaceBrowserExtensions(hello, at, extensions)
		if err != nil {
			t.Fatal(err)
		}
		original := browserHandshakeRecords(input, []byte{3, 1}, 0)
		for _, c := range []Config{{Method: 40, Padding: 128}, {Method: 53, Variant: 7}} {
			plan, err := CalculateBrowserTLS(c, original)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateBrowserTLS(c, plan); err != nil {
				t.Fatal(err)
			}
			changed := reconstructedBrowserHello(t, plan.Candidate)
			parsed, err := packet.ParseClientHello(changed[4:], 4)
			if err != nil {
				t.Fatal(err)
			}
			last := parsed.Extensions[len(parsed.Extensions)-1]
			if last.Type != 41 || !bytes.Equal(changed[last.Offset:last.Offset+last.Length], psk) {
				t.Fatal("padding or SNI ordering moved or changed the resumption extension")
			}
			if bytes.Equal(changed, input) {
				t.Fatal("selected TLS diagnostic did not alter the actual ClientHello")
			}
			if c.Method == 40 && parsed.PaddingLength != 128 {
				t.Fatal("existing padding was not replaced with the selected length")
			}
			for _, e := range parsed.Extensions {
				if e.Type == 0 && !bytes.Equal(changed[e.Offset:e.Offset+e.Length], sni) {
					t.Fatal("SNI bytes changed during extension ordering")
				}
			}
		}
	}
}

func TestBrowserTLSPlanRejectsMethodsWithOtherAdapters(t *testing.T) {
	original := actualBrowserLikeHello(t)
	for _, c := range []Config{{Method: 6}, {Method: 24, Variant: 1}} {
		if missing := BrowserMethodRequirements(c); len(missing) > 0 {
			t.Fatalf("real browser adapter hidden: %+v / %v", c, missing)
		}
		if _, err := CalculateBrowserTLS(c, original); err == nil {
			t.Fatalf("method %d silently accepted passthrough TLS plan", c.Method)
		}
	}
}

type browserTLSRoundTripConn struct {
	net.Conn
	config Config
	first  bool
	plan   BrowserTLSPlan
}

func (c *browserTLSRoundTripConn) Write(input []byte) (int, error) {
	if c.first {
		return c.Conn.Write(input)
	}
	c.first = true
	if len(input) < 5 {
		return 0, fmt.Errorf("missing first TLS record")
	}
	n := int(binary.BigEndian.Uint16(input[3:]))
	if n > len(input)-5 {
		return 0, fmt.Errorf("incomplete first TLS record")
	}
	plan, err := CalculateBrowserTLS(c.config, input[:5+n])
	if err != nil {
		return 0, err
	}
	if err = ValidateBrowserTLS(c.config, plan); err != nil {
		return 0, err
	}
	c.plan = plan
	wire := append(append([]byte(nil), plan.Candidate...), input[5+n:]...)
	if _, err = io.Copy(c.Conn, bytes.NewReader(wire)); err != nil {
		return 0, err
	}
	return len(input), nil
}

func TestBrowserTLSNewRecordAdapterCompletesAuthenticatedHandshake(t *testing.T) {
	cert, roots, err := disposableCertificate()
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		for _, c := range []Config{{Method: 39, Variant: 0}, {Method: 51, Variant: 0}, {Method: 52, Variant: 0}, {Method: 52, Variant: 7}, {Method: 53, Variant: 0}, {Method: 40, Variant: 0}, {Method: 53, Variant: 6}} {
			t.Run(fmt.Sprintf("TLS%x/%d/%d", version, c.Method, c.Variant), func(t *testing.T) {
				client, peer := net.Pipe()
				defer client.Close()
				defer peer.Close()
				_ = client.SetDeadline(time.Now().Add(2 * time.Second))
				_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
				serverDone := make(chan error, 1)
				go func() {
					server := tls.Server(peer, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: version, MaxVersion: version})
					err := server.HandshakeContext(context.Background())
					if err == nil {
						var request [2]byte
						_, err = io.ReadFull(server, request[:])
						if err == nil {
							_, err = server.Write(request[:])
						}
					}
					serverDone <- err
				}()
				traced := &browserTLSRoundTripConn{Conn: client, config: c}
				secure := tls.Client(traced, &tls.Config{RootCAs: roots, ServerName: "example.test", MinVersion: version, MaxVersion: version})
				err := secure.HandshakeContext(context.Background())
				diagnostic, _, _ := BrowserTLSOperation(c)
				if diagnostic {
					if err == nil {
						t.Fatal("transcript rewrite unexpectedly authenticated")
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if _, err = secure.Write([]byte("ok")); err != nil {
						t.Fatal(err)
					}
					var response [2]byte
					if _, err = io.ReadFull(secure, response[:]); err != nil || string(response[:]) != "ok" {
						t.Fatalf("authenticated application request failed: %v", err)
					}
				}
				_ = client.Close()
				if serverErr := <-serverDone; !diagnostic && serverErr != nil {
					t.Fatal(serverErr)
				}
			})
		}
	}
}
