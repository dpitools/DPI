package experiment

import (
	"medodpi/internal/packet"
	"testing"

	"github.com/google/gopacket/layers"
)

func TestMethod01WindowControlsScaleAndSequenceWrap(t *testing.T) {
	for _, seq := range []uint32{1001, 0xfffffff0} {
		for _, scale := range []uint8{0, 3, 14} {
			for _, variant := range []int{0, 1, 2, 3} {
				c := defaults(Config{Method: 1, Seq: seq, Window: 100, Scale: scale, Variant: variant})
				base, _ := Baseline(c)
				candidate, _ := Build(c)
				r, err := AnalyzeScenario(c, base, candidate)
				if err != nil {
					t.Fatal(err)
				}
				want := "OUTSIDE_OBSERVED_WINDOW"
				if variant == 3 {
					want = "INSIDE_OBSERVED_WINDOW"
				}
				if r.Steps[3].WindowCheck != want {
					t.Fatalf("seq=%x scale=%d variant=%d: %+v", seq, scale, variant, r.Steps[3])
				}
			}
		}
	}
}

func TestMethod03SeparatesIPAndTCPChecksumFailures(t *testing.T) {
	for variant := 0; variant <= 2; variant++ {
		frames, err := Build(Config{Method: 3, Variant: variant})
		if err != nil {
			t.Fatal(err)
		}
		p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
		if (p.IPChecksum == "valid") != (variant != 2) || (p.Checksum == "valid") != (variant != 0) {
			t.Fatalf("variant=%d IP=%s TCP=%s", variant, p.IPChecksum, p.Checksum)
		}
		if accepted := Simulate(frames, "strict").Accepted; (accepted == 1) != (variant == 1) {
			t.Fatal("strict checksum model ignored integrity failure")
		}
	}
}

func TestMethod04MD5RecognitionNeverClaimsAuthentication(t *testing.T) {
	for variant := 0; variant <= 3; variant++ {
		frames, err := Build(Config{Method: 4, Variant: variant})
		if err != nil {
			t.Fatal(err)
		}
		p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
		want := "INVALID_MD5_OPTION_LENGTH"
		if variant == 0 {
			want = "STRUCTURAL_OPTION_ONLY_AUTHENTICATION_NOT_VALIDATED"
		}
		if variant == 1 {
			want = ""
		}
		if p.MD5Status != want {
			t.Fatalf("variant %d: %s", variant, p.MD5Status)
		}
	}
}

func TestMethod05TimestampNegotiationAndSerialBoundaries(t *testing.T) {
	for _, row := range []struct {
		variant   int
		reference uint32
		want      string
	}{
		{0, 100000, "OLDER_THAN_REFERENCE"}, {1, 100000, "FRESH_OR_EQUAL"}, {2, 100000, "FRESH_OR_EQUAL"}, {3, 0xfffffffe, "FRESH_OR_EQUAL"}, {4, 100000, "AMBIGUOUS_SERIAL_DISTANCE"}, {5, 100000, "TIMESTAMPS_NOT_NEGOTIATED"}, {6, 100000, "MISSING_TIMESTAMP"},
	} {
		c := defaults(Config{Method: 5, Variant: row.variant, TSval: row.reference})
		base, _ := Baseline(c)
		candidate, _ := Build(c)
		r, err := AnalyzeScenario(c, base, candidate)
		if err != nil || r.Steps[3].TimestampCheck != row.want {
			t.Fatalf("variant %d: %+v %v", row.variant, r.Steps[3], err)
		}
	}
}

func TestMethods08Through11IndependentObserverPolicies(t *testing.T) {
	for _, id := range []int{8, 9, 10, 11} {
		c := defaults(Config{Method: id})
		base, _ := Baseline(c)
		candidate, _ := Build(c)
		r, err := AnalyzeScenario(c, base, candidate)
		if err != nil {
			t.Fatal(err)
		}
		v, ok := r.ObserverHypotheses.(map[string]any)
		if !ok {
			t.Fatal("observer hypotheses missing", id)
		}
		switch id {
		case 8:
			if v["HypothesesDisagree"] != true {
				t.Fatal("first-SYN and refresh policies merged")
			}
		case 9:
			if v["FinalState"] != "DESYNCHRONIZED" {
				t.Fatal("RESYNC transition missing")
			}
		case 10:
			if v["PermissiveRSTDeletesState"] != "TCB_REMOVED" || v["ChecksumAndTTLModel"] != "ESTABLISHED" {
				t.Fatal("checksum model accepted reset")
			}
		case 11:
			if v["SYNACKCreatesAndPinsDirection"].(map[string]any)["DirectionReversed"] != true {
				t.Fatal("direction policies merged")
			}
		}
	}
}
