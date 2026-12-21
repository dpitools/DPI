package dnsengine

import (
	"encoding/binary"
	"medodpi/internal/protocol/differential"
	"testing"
)

func TestDNSIndependentReferenceAndTCPFraming(t *testing.T) {
	input, _ := Case(29, 1)
	strict, ref := Analyze(input, "strict", "udp"), Analyze(input, "reference", "udp")
	if !strict.Complete || !ref.Complete {
		t.Fatalf("baseline DNS failed: %v / %v", strict.Errors, ref.Errors)
	}
	if d := differential.Compare(input, strict, ref); len(d.Differences) > 0 {
		t.Fatalf("semantic mismatch %+v", d.Differences)
	}
	framed := []byte{byte(len(input) >> 8), byte(len(input))}
	framed = append(framed, input...)
	twice := append(append([]byte{}, framed...), framed...)
	r := Analyze(twice, "strict", "tcp")
	if !r.Complete || len(r.Boundaries) != 2 {
		t.Fatalf("TCP framing %+v", r)
	}
	if Analyze(framed[:len(framed)-1], "strict", "tcp").Complete {
		t.Fatal("truncated TCP DNS accepted")
	}
}
func TestMethod29PointerDepthLoopsAndOffsets(t *testing.T) {
	deep, _ := Case(29, 0)
	strict, reference, experimental := Analyze(deep, "strict", "udp"), Analyze(deep, "reference", "udp"), Analyze(deep, "experimental", "udp")
	if strict.Complete || !reference.Complete || !experimental.Complete {
		t.Fatalf("depth policies wrong: strict=%v ref=%v experimental=%v", strict.Errors, reference.Errors, experimental.Errors)
	}
	m := experimental.Fields["Messages"].([]Message)[0]
	if m.Header.QR || m.Header.Answers != 0 || m.Header.Additionals != 40 || len(m.Records) != 40 {
		t.Fatalf("deep DNS query envelope wrong: %+v", m.Header)
	}
	for _, record := range m.Records {
		if record.Section != "additional" || record.Type != 16 || record.RDataHex != "00" {
			t.Fatal("chain is not additional TXT records")
		}
	}
	if len(differential.Compare(deep, strict, reference).Differences) == 0 {
		t.Fatal("depth rejection missing from comparison")
	}
	for _, variant := range []int{2, 3} {
		bad, _ := Case(29, variant)
		for _, profile := range []string{"strict", "reference", "experimental"} {
			r := Analyze(bad, profile, "udp")
			if r.Complete {
				t.Fatalf("bad pointer accepted by %s", profile)
			}
		}
	}
}
func TestMethod30FlagsCountsAndTruncationMeaning(t *testing.T) {
	bad, _ := Case(30, 0)
	for _, p := range []string{"strict", "reference", "experimental"} {
		if Analyze(bad, p, "udp").Complete {
			t.Fatal("record mismatch accepted")
		}
	}
	tc, _ := Case(30, 2)
	r := Analyze(tc, "strict", "udp")
	if !r.Complete || len(r.Warnings) == 0 {
		t.Fatal("legal TC flag mislabeled malformed or hidden")
	}
	z, _ := Case(30, 3)
	if Analyze(z, "strict", "udp").Complete || !Analyze(z, "experimental", "udp").Complete {
		t.Fatal("reserved Z profile distinction missing")
	}
	// AD and CD are defined flags and must not be conflated with reserved Z.
	baseline, _ := Case(30, 1)
	baseline[3] |= 0x30
	if !Analyze(baseline, "strict", "udp").Complete {
		t.Fatal("AD/CD rejected as reserved")
	}
}
func TestDNSRecordsAndEDNS(t *testing.T) {
	b, _ := Case(29, 1)
	binary.BigEndian.PutUint16(b[6:], 1)
	binary.BigEndian.PutUint16(b[10:], 1)
	b = append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 127, 0, 0, 1)
	b = append(b, 0, 0, 41, 4, 208, 0, 0, 128, 0, 0, 8, 0, 10, 0, 4, 1, 2, 3, 4)
	a, ref := Analyze(b, "strict", "udp"), Analyze(b, "reference", "udp")
	if !a.Complete || !ref.Complete {
		t.Fatalf("EDNS %+v / %+v", a.Errors, ref.Errors)
	}
	if len(differential.Compare(b, a, ref).Differences) > 0 {
		t.Fatalf("EDNS comparison %+v", differential.Compare(b, a, ref).Differences)
	}
	m := a.Fields["Messages"].([]Message)[0]
	if len(m.Records) != 2 || m.Records[1].Parsed["DNSSECOK"] != true {
		t.Fatal("record metadata absent")
	}
}
func TestDNSMalformedBounds(t *testing.T) {
	input, _ := Case(29, 1)
	for i := 0; i < len(input); i++ {
		r := Analyze(input[:i], "strict", "udp")
		if r.Complete {
			t.Fatalf("prefix %d accepted", i)
		}
	}
	excessive := append([]byte{}, input...)
	binary.BigEndian.PutUint16(excessive[4:], 65535)
	if Analyze(excessive, "strict", "udp").Complete || Analyze(excessive, "reference", "udp").Complete {
		t.Fatal("excessive records accepted")
	}
	if Analyze(input, "strict", "sctp").Complete {
		t.Fatal("unknown transport")
	}
}
func FuzzDNSParsers(f *testing.F) {
	for id := 29; id <= 30; id++ {
		for variant := 0; variant <= 3; variant++ {
			b, _ := Case(id, variant)
			f.Add(b)
		}
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65535 {
			t.Skip()
		}
		for _, p := range []string{"strict", "reference", "experimental"} {
			for _, transport := range []string{"udp", "tcp"} {
				r := Analyze(b, p, transport)
				if r.Unconsumed < 0 || r.Unconsumed > len(b) {
					t.Fatal("invalid remainder")
				}
			}
		}
	})
}

func BenchmarkDNSAnalyze(b *testing.B) {
	input, _ := Case(29, 0)
	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	for i := 0; i < b.N; i++ {
		Analyze(input, "experimental", "udp")
	}
}
