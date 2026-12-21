package differential

import (
	"context"
	"strings"
	"testing"
)

func TestComparisonPreservesArtifactAndNamesExactFields(t *testing.T) {
	a, b := NewResult("HTTP", "a", "test", 3), NewResult("HTTP", "b", "test", 3)
	a.Fields["Host"] = "one.test"
	b.Fields["Host"] = "two.test"
	a.Complete = true
	b.Complete = true
	input := []byte("abc")
	r := Compare(input, a, b)
	if len(r.Differences) != 1 || r.Differences[0].Path != "$.Fields.Host" || string(input) != "abc" || r.ArtifactSHA256 != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("bad comparison %+v", r)
	}
}
func TestMetadataDoesNotFabricateSemanticDifference(t *testing.T) {
	a, b := NewResult("DNS", "native", "test", 0), NewResult("DNS", "reference", "reference", 0)
	if len(Compare(nil, a, b).Differences) != 0 {
		t.Fatal("parser identity counted as protocol divergence")
	}
}
func TestDifferenceBoundAndRunBound(t *testing.T) {
	a, b := NewResult("test", "a", "a", 0), NewResult("test", "b", "b", 0)
	for i := 0; i < 600; i++ {
		key := strings.Repeat("x", i+1)
		a.Fields[key] = 1
		b.Fields[key] = 2
	}
	r := Compare(nil, a, b)
	if len(r.Differences) != MaxDifferences || !r.Truncated {
		t.Fatal("comparison output not bounded")
	}
	if _, e := Run(context.Background(), make([]byte, MaxInput+1)); e == nil {
		t.Fatal("oversized input accepted")
	}
}
