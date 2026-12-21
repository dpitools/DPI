package flow_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/gopacket/layers"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

func TestStreamPreservesMissingBytesBeforeObservedFIN(t *testing.T) {
	for _, seq := range []uint32{1001, 0xfffffffc} {
		for _, payload := range []string{"", "ABCD"} {
			tr := flow.New()
			frames, err := experiment.Baseline(experiment.Config{Seq: seq})
			if err != nil {
				t.Fatal(err)
			}
			for i, frame := range frames[:3] {
				tr.Add(packet.Decode(frame.Bytes, frame.Info, layers.LinkTypeEthernet, uint64(i+1)))
			}
			add := func(flags string, start uint32, body string) {
				tr.Add(&packet.Packet{Number: 4, Timestamp: time.Unix(1700000000, 4000000),
					Source: "10.10.1.2", Destination: "10.10.2.2", SrcPort: 40000, DstPort: 8080,
					HeaderLength: 20, Flags: flags, Seq: start, Ack: 5001,
					Payload: []byte(body), PayloadLength: len(body)})
			}
			if payload != "" {
				add("PA", seq, payload)
			}
			add("FA", seq+uint32(len(payload))+4, "")
			snapshot := tr.List()[0].Snapshot()
			for _, policy := range []string{"first", "last"} {
				s := snapshot.Stream(policy)[0]
				if s.Gaps != 1 || s.Bytes != len(payload) || !strings.Contains(s.Text, "CAPTURE GAP") {
					t.Fatalf("seq=%d payload=%q policy=%s: missing tail concealed: %+v", seq, payload, policy, s)
				}
			}
			// A later observation of the missing range closes the gap without
			// inventing bytes or retaining a permanent incomplete state.
			add("PA", seq+uint32(len(payload)), "TAIL")
			s := tr.List()[0].Stream("first")[0]
			if s.Gaps != 0 || s.Text != payload+"TAIL" {
				t.Fatalf("filled tail not reconstructed: %+v", s)
			}
		}
	}
}
