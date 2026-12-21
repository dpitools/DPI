package quicengine

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestMethod45AuthenticatedReservedBitsAndMalformedControls(t *testing.T) {
	for variant := 0; variant <= 7; variant++ {
		t.Run(fmt.Sprint(variant), func(t *testing.T) {
			input, err := Case(45, variant)
			if err != nil {
				t.Fatal(err)
			}
			original := append([]byte(nil), input...)
			r := Analyze(input, "strict")
			if !bytes.Equal(input, original) {
				t.Fatal("input mutated")
			}
			if r.Accepted != (variant == 1) {
				t.Fatalf("conformance v%d: %+v", variant, r)
			}
			if r.Authenticated != (variant <= 3) {
				t.Fatalf("authentication v%d: %+v", variant, r)
			}
			if variant <= 3 {
				h := r.Headers[0]
				expected := []uint8{4, 0, 8, 12}[variant]
				if h.ReservedBits == nil || *h.ReservedBits != expected || h.ProtectedHeaderHex == "" || h.UnprotectedHeaderHex == "" {
					t.Fatalf("missing header evidence: %+v", h)
				}
				if variant != 1 && !strings.Contains(strings.Join(r.Errors, " "), "PROTOCOL_VIOLATION") {
					t.Fatal("missing conformance violation")
				}
			}
			if variant == 6 && (r.Headers[0].ReservedBits != nil || strings.Contains(strings.Join(r.Errors, " "), "PROTOCOL_VIOLATION")) {
				t.Fatal("unauthenticated mutation produced an authenticated violation")
			}
			if variant == 5 && (len(r.Warnings) == 0 || len(r.Frames) != 0) {
				t.Fatal("unsupported version decoded as v1")
			}
		})
	}
}

func TestMethod46FragmentedCryptoReconstruction(t *testing.T) {
	hello, _ := QUICClientHello("example.test")
	for variant := 0; variant <= 10; variant++ {
		t.Run(fmt.Sprint(variant), func(t *testing.T) {
			input, err := Case(46, variant)
			if err != nil {
				t.Fatal(err)
			}
			r := Analyze(input, "strict")
			complete := variant != 4 && variant != 6 && variant != 7 && variant != 8
			if !r.Authenticated || r.Complete != complete {
				t.Fatalf("v%d: %+v", variant, r)
			}
			if complete && (r.Crypto.Hex != hexString(hello) || len(r.Handshakes) != 1 || !r.Handshakes[0].Complete || r.Handshakes[0].ClientHello.SNI != "example.test") {
				t.Fatalf("wrong reconstruction: %+v", r)
			}
			if (variant == 2 || variant == 9) && len(r.Headers) != 2 {
				t.Fatal("packet boundaries merged")
			}
			if (variant == 3 || variant == 9) && r.Crypto.OutOfOrderFrames == 0 {
				t.Fatal("arrival order hidden")
			}
			if variant == 4 && len(r.Crypto.Missing) != 1 {
				t.Fatal("missing byte range hidden")
			}
			if (variant == 5 || variant == 10) && r.Crypto.DuplicateBytes == 0 {
				t.Fatal("identical overlap hidden")
			}
			if variant == 6 && (r.Crypto.ConflictingBytes != 1 || r.Accepted || len(r.Errors) == 0) {
				t.Fatal("conflicting overlap accepted")
			}
			if variant == 7 && (len(r.Handshakes) != 1 || r.Handshakes[0].Complete) {
				t.Fatal("truncated handshake reported complete")
			}
			if variant == 8 && (r.Accepted || len(r.Errors) == 0) {
				t.Fatal("invalid length accepted")
			}
		})
	}
}
