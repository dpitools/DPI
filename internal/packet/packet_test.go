package packet_test

import (
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"math/rand"
	"medodpi/internal/experiment"
	"medodpi/internal/packet"
	"testing"
)

func TestChecksumsAndOptionOffsets(t *testing.T) {
	for _, id := range []int{1, 2, 3, 4, 5, 6, 17} {
		frames, e := experiment.Build(experiment.Config{Method: id})
		if e != nil {
			t.Fatal(e)
		}
		p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
		if p.HeaderLength < 20 {
			t.Fatalf("method %d: no TCP", id)
		}
		want := "valid"
		if id == 3 {
			want = "invalid or TX offload artifact"
		}
		if p.Checksum != want {
			t.Fatalf("method %d checksum: %s", id, p.Checksum)
		}
		if id == 4 && p.HeaderLength != 40 {
			t.Fatalf("MD5 option length: %d", p.HeaderLength)
		}
	}
}
func TestMalformedInputsDoNotPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for n := 0; n < 350; n++ {
		b := make([]byte, n)
		rng.Read(b)
		packet.Decode(b, gopacket.CaptureInfo{CaptureLength: n, Length: n}, layers.LinkTypeEthernet, 1)
		packet.TLS(b, 0)
	}
}
func TestTLSFixtureReconstructsSNI(t *testing.T) {
	frames, e := experiment.Build(experiment.Config{Method: 7, Variant: 1})
	if e != nil {
		t.Fatal(e)
	}
	p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
	b := p.Payload
	var handshake []byte
	for len(b) > 0 {
		if len(b) < 5 {
			t.Fatal("incomplete record")
		}
		n := int(b[3])<<8 | int(b[4])
		if n > len(b)-5 {
			t.Fatal("bad record length")
		}
		handshake = append(handshake, b[5:5+n]...)
		b = b[5+n:]
	}
	if int(handshake[1])<<16|int(handshake[2])<<8|int(handshake[3]) != len(handshake)-4 {
		t.Fatal("handshake length changed")
	}
	record := append([]byte{22, 3, 3, byte(len(handshake) >> 8), byte(len(handshake))}, handshake...)
	fields, _ := packet.TLS(record, 0)
	seen := false
	for _, f := range fields {
		if f.Name == "Visible SNI" && f.Value == "example.test" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("ClientHello SNI not reconstructed")
	}
}
func BenchmarkDecode(b *testing.B) {
	frames, _ := experiment.Baseline(experiment.Config{})
	p := frames[len(frames)-1]
	b.ReportAllocs()
	b.SetBytes(int64(len(p.Bytes)))
	for i := 0; i < b.N; i++ {
		packet.Decode(p.Bytes, p.Info, layers.LinkTypeEthernet, uint64(i))
	}
}

func TestTLSStreamJoinsFragmentedHandshake(t *testing.T) {
	frames, _ := experiment.Build(experiment.Config{Method: 7, Variant: 1})
	p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
	fields, warnings := packet.TLSStream(p.Payload)
	found := false
	for _, f := range fields {
		if f.Name == "Visible SNI" && f.Value == "example.test" {
			found = true
			if f.Length != 0 {
				t.Fatal("must not invent per-packet byte offsets for stream fields")
			}
		}
	}
	if !found || len(warnings) > 0 {
		t.Fatalf("record reassembly failed: %v", warnings)
	}
}
