package flow_test

import (
	"github.com/google/gopacket/layers"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"testing"
	"time"
)

func TestHandshakeAndDirectionalWindowScale(t *testing.T) {
	tr := flow.New()
	frames, _ := experiment.Baseline(experiment.Config{Window: 100, Scale: 7})
	for i, f := range frames {
		p := packet.Decode(f.Bytes, f.Info, layers.LinkTypeEthernet, uint64(i+1))
		tr.Add(p)
		if i == 1 {
			f := tr.List()[0]
			if *f.Directions[1].EffectiveWindow != 100 {
				t.Fatal("SYN/ACK window must not be scaled")
			}
		}
	}
	f := tr.List()[0]
	if !f.Handshake || !f.WindowNegotiated {
		t.Fatal("handshake/window negotiation not tracked")
	}
	if *f.Directions[0].EffectiveWindow != 12800 {
		t.Fatal("client advertised window scaling")
	}
	if f.Directions[1].Initial == nil || *f.Directions[1].Initial != 5000 {
		t.Fatal("server ISN")
	}
}
func TestMidstreamUnknownScaleAndReassemblyPolicies(t *testing.T) {
	tr := flow.New()
	p := &packet.Packet{Number: 1, Timestamp: time.Now(), Source: "10.0.0.1", Destination: "10.0.0.2", SrcPort: 1000, DstPort: 80, HeaderLength: 20, Protocol: "TCP", Flags: "PA", Seq: 0xfffffffe, Payload: []byte("abcd"), PayloadLength: 4}
	tr.Add(p)
	q := *p
	q.Number = 2
	q.Seq = 0
	q.Payload = []byte("XY")
	q.PayloadLength = 2
	tr.Add(&q)
	f := tr.List()[0]
	if f.Directions[0].EffectiveWindow != nil {
		t.Fatal("midstream scale must stay unknown")
	}
	if f.Stream("first")[0].Text != "abcd" || f.Stream("last")[0].Text != "abXY" {
		t.Fatal("wrap-aware overlap policy")
	}
	if f.Directions[0].Overlaps != 1 {
		t.Fatal("overlap not detected")
	}
}
func TestFlowReuseAndRetention(t *testing.T) {
	tr := flow.New()
	tr.Limit = 2
	for i := 0; i < 4; i++ {
		p := &packet.Packet{Timestamp: time.Now(), Source: "10.0.0.1", Destination: "10.0.0.2", SrcPort: 1000, DstPort: 80, HeaderLength: 20, Protocol: "TCP", Flags: "S", Seq: uint32(i + 1)}
		tr.Add(p)
	}
	if len(tr.List()) != 2 || tr.Evictions != 2 {
		t.Fatal("reused tuple generations must not grow unbounded")
	}
}
