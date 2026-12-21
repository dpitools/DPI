package packet

import (
	"encoding/binary"
	"testing"
)

func TestEmptyTLSInputIsNotComplete(t *testing.T) {
	r := AnalyzeTLS(nil, 0)
	if r.Complete || len(r.Errors)+len(r.Warnings) == 0 {
		t.Fatalf("missing TLS bytes reported as complete: %+v", r)
	}
}

func TestClientHelloRejectsEmptyExtensionLists(t *testing.T) {
	hello, err := BuildClientHello("example.test", 0)
	if err != nil {
		t.Fatal(err)
	}
	body := hello[4:]
	parsed, err := ParseClientHello(body, 0)
	if err != nil {
		t.Fatal(err)
	}
	start := parsed.Extensions[0].Offset
	for _, kind := range []uint16{0, 16} {
		t.Run(map[uint16]string{0: "SNI", 16: "ALPN"}[kind], func(t *testing.T) {
			// Preserve the valid ClientHello prefix and replace only the extension
			// vector. The extension body advertises an empty two-byte list.
			b := append([]byte(nil), body[:start]...)
			binary.BigEndian.PutUint16(b[start-2:], 6)
			b = append(b, byte(kind>>8), byte(kind), 0, 2, 0, 0)
			if _, err := ParseClientHello(b, 0); err == nil {
				t.Fatal("empty extension list was accepted")
			}
		})
	}
	// Omitting extensions remains a valid legacy ClientHello structure.
	if _, err := ParseClientHello(body[:start-2], 0); err != nil {
		t.Fatalf("legacy ClientHello without extensions rejected: %v", err)
	}
}

func FuzzTLSFraming(f *testing.F) {
	hello, _ := BuildClientHello("example.test", 0)
	f.Add(append([]byte{22, 3, 3, byte(len(hello) >> 8), byte(len(hello))}, hello...))
	f.Add([]byte{})
	f.Add([]byte{22, 3, 3, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			return
		}
		r := AnalyzeTLS(b, 0)
		if r.Complete && (len(r.Errors) > 0 || len(r.Records) == 0) {
			t.Fatalf("invalid complete TLS classification: %+v", r)
		}
		for _, record := range r.Records {
			if r.Complete && !record.Complete {
				t.Fatal("incomplete record marked complete")
			}
		}
		_, _ = ParseClientHello(b, 0)
	})
}
