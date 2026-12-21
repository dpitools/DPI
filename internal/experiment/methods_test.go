package experiment

import (
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
	"medodpi/internal/storage"
	"testing"
)

func TestAllOriginalMethodsAndIndependentBuilders(t *testing.T) {
	m := Methods()
	if len(m) != MethodCount {
		t.Fatal("registry coverage")
	}
	seen := map[int]bool{}
	for _, x := range m {
		if seen[x.ID] || x.Name == "" || x.Description == "" || len(x.Source) == 0 {
			t.Fatalf("invalid descriptor %+v", x)
		}
		seen[x.ID] = true
		if x.ID == 12 || x.ID >= 24 {
			continue
		}
		frames, e := Build(Config{Method: x.ID})
		if e != nil || len(frames) == 0 {
			t.Fatalf("method %d: %v", x.ID, e)
		}
	}
}
func TestPacketCountsAndRoles(t *testing.T) {
	for _, c := range []struct{ id, n int }{{18, 3}, {19, 2}, {21, 2}, {22, 9}, {23, 10}} {
		f, _ := Build(Config{Method: c.id})
		if len(f) != c.n {
			t.Fatalf("method %d packet count", c.id)
		}
		if c.id == 18 || c.id == 19 || c.id == 23 {
			p := packet.Decode(f[0].Bytes, f[0].Info, layers.LinkTypeEthernet, 1)
			if p.Source != "10.10.2.2" {
				t.Fatal("server fixture generated on client side")
			}
		}
	}
}
func TestBoundaryConvention(t *testing.T) {
	c := Config{Method: 1, Seq: 1001, Ack: 5001, Window: 100, Scale: 2}
	a, _ := Build(c)
	p := packet.Decode(a[0].Bytes, a[0].Info, layers.LinkTypeEthernet, 1)
	if p.Seq != 1401 {
		t.Fatal("exclusive window boundary must use receiver next byte")
	}
	c.Variant = 1
	b, _ := Build(c)
	q := packet.Decode(b[0].Bytes, b[0].Info, layers.LinkTypeEthernet, 1)
	if q.Seq != 1402 {
		t.Fatal("workbook +1 convention must remain separate")
	}
}
func TestSimulatedTrialsAndAdaptiveSelection(t *testing.T) {
	dir := t.TempDir()
	s, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.DB.Close()
	m := NewManager(dir, s)
	r, e := m.Run(Config{Method: 3, Profile: "permissive", Trials: 3})
	if e != nil {
		t.Fatal(e)
	}
	if r.Execution != "SIMULATED" || len(r.Trials) != 3 || r.Outcome != "SIMULATED_DIVERGENCE" {
		t.Fatal("model evidence mislabeled")
	}
	selection, e := m.Run(Config{Method: 12, Profile: "permissive"})
	if e != nil || selection.SelectedStrategy != 3 {
		t.Fatal("measurement-based selection", e)
	}
	if _, e = m.Run(Config{Method: 13, Execution: "live"}); e == nil {
		t.Fatal("unverified active server-side execution must fail closed")
	}
}

func TestFiveIndependentNegativeConformanceModules(t *testing.T) {
	results := NegativeTests()
	if len(results) != 5 {
		t.Fatal("negative tests must stay outside the 23-method registry")
	}
	for _, r := range results {
		if r["Conformance"] != "PASS" || r["Status"] != "UNSUPPORTED_CLAIM" {
			t.Fatal("negative protocol result", r)
		}
	}
}
