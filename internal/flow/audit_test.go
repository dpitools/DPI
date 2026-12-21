package flow_test

import (
	"github.com/google/gopacket/layers"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"strings"
	"testing"
	"time"
)

func baselineTracker(t *testing.T) *flow.Tracker {
	t.Helper()
	tr := flow.New()
	frames, _ := experiment.Baseline(experiment.Config{})
	for i, f := range frames[:3] {
		tr.Add(packet.Decode(f.Bytes, f.Info, layers.LinkTypeEthernet, uint64(i+1)))
	}
	return tr
}
func TestAuditGapFillIsNotRetransmission(t *testing.T) {
	tr := baselineTracker(t)
	for i, seq := range []uint32{1005, 1001} {
		tr.Add(&packet.Packet{Number: uint64(4 + i), Timestamp: time.Unix(1700000000, int64(i+4)*1000000), Source: "10.10.1.2", Destination: "10.10.2.2", SrcPort: 40000, DstPort: 8080, HeaderLength: 20, Flags: "PA", Seq: seq, Ack: 5001, Payload: []byte("ABCD"), PayloadLength: 4})
	}
	f := tr.List()[0]
	if f.Directions[0].Retransmissions != 0 {
		t.Fatal("first observation of gap bytes mislabeled retransmission")
	}
	if f.Stream("first")[0].Gaps != 0 {
		t.Fatal("filled gap must not stay missing")
	}
}
func TestAuditLeadingCaptureGapMustBeVisible(t *testing.T) {
	tr := baselineTracker(t)
	tr.Add(&packet.Packet{Number: 4, Timestamp: time.Unix(1700000000, 4000000), Source: "10.10.1.2", Destination: "10.10.2.2", SrcPort: 40000, DstPort: 8080, HeaderLength: 20, Flags: "PA", Seq: 1005, Ack: 5001, Payload: []byte("ABCD"), PayloadLength: 4})
	s := tr.List()[0].Stream("first")[0]
	if s.Gaps != 1 || !strings.Contains(s.Text, "CAPTURE GAP") || s.SequenceBase != 1001 {
		t.Fatalf("leading missing sequence bytes hidden: %+v", s)
	}
}
func TestAuditBadSYNACKCannotProveHandshake(t *testing.T) {
	tr := flow.New()
	tr.Add(&packet.Packet{Timestamp: time.Now(), Source: "a", Destination: "b", SrcPort: 1234, DstPort: 80, HeaderLength: 20, Flags: "S", Seq: 1000})
	tr.Add(&packet.Packet{Timestamp: time.Now(), Source: "b", Destination: "a", SrcPort: 80, DstPort: 1234, HeaderLength: 20, Flags: "SA", Seq: 5000, Ack: 9999})
	tr.Add(&packet.Packet{Timestamp: time.Now(), Source: "a", Destination: "b", SrcPort: 1234, DstPort: 80, HeaderLength: 20, Flags: "A", Seq: 1001, Ack: 5001})
	if tr.List()[0].Handshake {
		t.Fatal("invalid SYNACK acknowledgment used to infer established connection")
	}
}

func TestFlowSnapshotOwnsNestedMutableData(t *testing.T) {
	initial := uint32(1001)
	original := &flow.Flow{
		Protocols:  []string{"TCP"},
		Directions: [2]flow.Direction{{Initial: &initial, Segments: []flow.Segment{{Seq: initial, Data: []byte("DATA")}}}},
	}
	snapshot := original.Snapshot()
	if len(snapshot.Protocols) == 0 || len(snapshot.Directions[0].Segments) == 0 {
		t.Fatal("fixture flow did not contain protocol and segment data")
	}
	protocol := original.Protocols[0]
	data := original.Directions[0].Segments[0].Data[0]
	initialValue := *original.Directions[0].Initial
	snapshot.Protocols[0] = "mutated"
	snapshot.Directions[0].Segments[0].Data[0] ^= 0xff
	*snapshot.Directions[0].Initial++
	if original.Protocols[0] != protocol || original.Directions[0].Segments[0].Data[0] != data || *original.Directions[0].Initial != initialValue {
		t.Fatal("snapshot mutation changed tracker-owned flow data")
	}
}
