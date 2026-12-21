package dnsengine

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestMethod43PointerPlacementAndIndependentParsers(t *testing.T) {
	for variant := 0; variant <= 7; variant++ {
		t.Run(fmt.Sprint(variant), func(t *testing.T) {
			input, err := Case(43, variant)
			if err != nil {
				t.Fatal(err)
			}
			strict, permissive, reference := Analyze(input, "strict", "udp"), Analyze(input, "experimental", "udp"), Analyze(input, "reference", "udp")
			valid := variant >= 1 && variant <= 5 && variant != 2
			if strict.Complete != valid {
				t.Fatalf("strict v%d: %+v", variant, strict)
			}
			if permissive.Complete != (variant <= 5) {
				t.Fatalf("permissive v%d: %+v", variant, permissive)
			}
			if valid && !reference.Complete {
				t.Fatalf("independent reference: %+v", reference)
			}
			m := permissive.Fields["Messages"].([]Message)[0]
			if variant <= 5 && (len(m.Questions) == 0 || m.Questions[0].Name != "endpoint.test") {
				t.Fatalf("expanded name lost: %+v", m)
			}
			if variant == 0 || variant == 2 {
				rejected := strict.Fields["Messages"].([]Message)[0]
				if len(rejected.Pointers) != 1 || rejected.Pointers[0].Direction != "forward" || rejected.Pointers[0].Offset != 12 {
					t.Fatalf("rejected pointer metadata missing: %+v", rejected)
				}
			}
			if variant == 2 || variant == 4 {
				if len(m.Records) != 1 || m.Records[0].Type != 41 || m.Records[0].Parsed["UDPSize"] != uint16(1232) {
					t.Fatalf("EDNS not decoded: %+v", m)
				}
			}
			if variant == 5 && (len(m.Questions) != 2 || m.Questions[1].Name != "endpoint.test" || m.Pointers[0].Direction != "backward") {
				t.Fatalf("split-label reference: %+v", m)
			}
		})
	}
}

func TestMethod44QuestionCountsTypesAndBoundaries(t *testing.T) {
	for variant := 0; variant <= 9; variant++ {
		t.Run(fmt.Sprint(variant), func(t *testing.T) {
			input, err := Case(44, variant)
			if err != nil {
				t.Fatal(err)
			}
			for _, profile := range []string{"strict", "reference", "experimental"} {
				r := Analyze(input, profile, "udp")
				valid := variant != 3 && variant != 7 && variant != 8
				if r.Complete != valid {
					t.Fatalf("v%d %s: %+v", variant, profile, r)
				}
				m := r.Fields["Messages"].([]Message)[0]
				if m.Header.Questions != binary.BigEndian.Uint16(input[4:6]) {
					t.Fatal("declared count lost")
				}
				if valid && len(m.Questions) != int(m.Header.Questions) {
					t.Fatal("parsed questions disagree with declared count")
				}
				if valid && profile != "reference" {
					for _, q := range m.Questions {
						if q.Start < 12 || q.End <= q.Start || q.End > len(input) {
							t.Fatalf("bad boundary: %+v", q)
						}
					}
				}
				if variant == 4 && m.Questions[1].Type != 28 {
					t.Fatal("QTYPE missing")
				}
				if variant == 5 && m.Questions[1].Class != 3 {
					t.Fatal("QCLASS missing")
				}
				if variant == 6 && m.Questions[1].Name != m.Questions[0].Name {
					t.Fatal("cross-question reference lost")
				}
			}
		})
	}
}
