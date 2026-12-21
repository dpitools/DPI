package networkengine

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func ipv6AtomicFragment(next byte, payload []byte) []byte {
	raw := make([]byte, 48, 48+len(payload))
	raw[0], raw[6], raw[7] = 0x60, 44, 64
	binary.BigEndian.PutUint16(raw[4:6], uint16(8+len(payload)))
	raw[23], raw[39] = 1, 2
	raw[40] = next
	binary.BigEndian.PutUint32(raw[44:48], 1234)
	return append(raw, payload...)
}

func TestIPv6AtomicFragmentContinuesExtensionChain(t *testing.T) {
	// Fragment -> Destination Options -> Destination Options -> UDP.
	payload := make([]byte, 24)
	payload[0], payload[8] = 60, 17
	binary.BigEndian.PutUint16(payload[20:22], 8)
	d := ParseIP(ipv6AtomicFragment(60, payload))
	if len(d.Errors) != 0 || d.Protocol != 17 || d.HeaderLength != 64 || len(d.Payload) != 8 || len(d.Headers) != 3 {
		t.Fatalf("extension chain after atomic fragment stopped early: %+v", d)
	}
}

func TestIPv6AtomicFragmentsAreProcessedIndependently(t *testing.T) {
	var capture bytes.Buffer
	w := pcapgo.NewWriter(&capture)
	if err := w.WriteFileHeader(65535, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	for _, payload := range []string{"first", "second"} {
		frame := make([]byte, 14)
		binary.BigEndian.PutUint16(frame[12:14], 0x86dd)
		frame = append(frame, ipv6AtomicFragment(59, []byte(payload))...)
		if err := w.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(100, 0), CaptureLength: len(frame), Length: len(frame)}, frame); err != nil {
			t.Fatal(err)
		}
	}
	r := Analyze(capture.Bytes(), "IP", "strict")
	if !r.Complete || len(r.Errors) != 0 || len(r.Fields["FragmentGroups"].([]Group)) != 0 {
		t.Fatalf("independent IPv6 atomic fragments were pooled for reassembly: %+v", r)
	}
}

func TestNetworkPCAPRejectsOversizedAndTruncatedRecords(t *testing.T) {
	for name, captured := range map[string]uint32{"truncated": 16, "oversized": 1<<20 + 1} {
		t.Run(name, func(t *testing.T) {
			var input bytes.Buffer
			w := pcapgo.NewWriter(&input)
			if err := w.WriteFileHeader(^uint32(0), layers.LinkTypeEthernet); err != nil {
				t.Fatal(err)
			}
			// One valid packet ensures a silently discarded record would otherwise
			// leave the parser claiming the complete capture was analyzed.
			frame := make([]byte, 14)
			binary.BigEndian.PutUint16(frame[12:14], 0x86dd)
			frame = append(frame, ipv6AtomicFragment(59, []byte("payload"))...)
			if err := w.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(100, 0), CaptureLength: len(frame), Length: len(frame)}, frame); err != nil {
				t.Fatal(err)
			}
			var record [16]byte
			binary.LittleEndian.PutUint32(record[8:12], captured)
			binary.LittleEndian.PutUint32(record[12:16], captured)
			input.Write(record[:]) // Advertised payload is absent.
			r := Analyze(input.Bytes(), "IP", "strict")
			if r.Complete || len(r.Errors) == 0 {
				t.Fatalf("malformed record silently discarded: complete=%v errors=%v", r.Complete, r.Errors)
			}
		})
	}
}

func TestFragmentIdentityBoundariesTimeoutAndConflicts(t *testing.T) {
	at := time.Unix(100, 0)
	a := Fragment{Offset: 0, More: true, Bytes: []byte("12345678"), At: at}
	b := Fragment{Offset: 8, Bytes: []byte("END"), At: at}
	g := reassemble("flow", "strict", []Fragment{b, a}, at)
	if !g.Complete || string(g.Reassembled) != "12345678END" {
		t.Fatal(g)
	}
	g = reassemble("flow", "strict", []Fragment{a}, at)
	if g.Complete || len(g.Reassembled) > 0 {
		t.Fatal("missing final accepted")
	}
	g = reassemble("flow", "strict", []Fragment{a, b}, at.Add(31*time.Second))
	if !g.Complete {
		t.Fatal("already complete group incorrectly expired")
	}
	b.At = at.Add(31 * time.Second)
	g = reassemble("flow", "strict", []Fragment{a, b}, b.At)
	if !g.TimedOut || g.Complete {
		t.Fatal("expired group accepted")
	}
	b.Offset = 65535
	g = reassemble("flow", "strict", []Fragment{a, b}, at)
	if g.Complete || len(g.Errors) == 0 {
		t.Fatal("invalid offset accepted")
	}
}

func TestShortAndUnknownNetworkInputs(t *testing.T) {
	for _, raw := range [][]byte{nil, {0x45}, {0x60}, make([]byte, 40)} {
		if len(ParseIP(raw).Errors) == 0 {
			t.Fatal("invalid raw IP accepted")
		}
	}
	for _, raw := range [][]byte{nil, []byte("bad pcap")} {
		r := Analyze(raw, "IP", "strict")
		if r.Complete || len(r.Errors) == 0 {
			t.Fatal("invalid PCAP accepted")
		}
	}
}

func FuzzIPBoundaries(f *testing.F) {
	f.Add([]byte{0x45})
	f.Add(make([]byte, 40))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65575 {
			return
		}
		d := ParseIP(b)
		_ = ParseUDP(d, false)
		_ = ParseUDP(d, true)
	})
}
