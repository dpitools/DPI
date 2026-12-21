package tcpanalysis

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"io"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"medodpi/internal/tcp"
	"strings"
)

type Event struct {
	Packet                                                              uint64
	Source, Destination, Flags, StateBefore, Classification, Confidence string
	Seq, Ack                                                            uint32
	TTL                                                                 uint8
	Timestamp                                                           string
	ExpectedSequence                                                    *uint32
	PriorPacket                                                         uint64
}
type Report struct {
	Packets      []*packet.Packet
	Flows        []*flow.Flow
	Responses    []Event
	SYNSequences []uint32
	Evidence     string
}

func AnalyzePCAP(input []byte) (Report, error) {
	out := Report{Flows: []*flow.Flow{}, Responses: []Event{}, SYNSequences: []uint32{}, Evidence: "Passive consistency checks and inferred shared TCP state. Origin, endpoint acceptance and active filtering are not established."}
	if len(input) > 16<<20 {
		return out, fmt.Errorf("TCP analysis input exceeds 16 MiB")
	}
	r, e := pcapgo.NewReader(bytes.NewReader(input))
	if e != nil {
		return out, e
	}
	// Never allocate a packet buffer from the input's advertised snapshot size.
	r.SetSnaplen(1 << 20)
	tr := flow.New()
	var n uint64
	for {
		raw, ci, e := r.ReadPacketData()
		if e == io.EOF && ci.CaptureLength > 0 {
			e = io.ErrUnexpectedEOF
		}
		if e != nil {
			if errors.Is(e, io.EOF) {
				break
			}
			return out, e
		}
		n++
		if n > 12000 {
			return out, fmt.Errorf("packet analysis bound exceeded")
		}
		p := packet.Decode(raw, ci, layers.LinkType(r.LinkType()), n)
		if p.Transport == "TCP" || p.DecodeError {
			out.Packets = append(out.Packets, p)
		}
		if p.Transport != "TCP" {
			continue
		}
		if strings.Contains(p.Flags, "S") {
			out.SYNSequences = append(out.SYNSequences, p.Seq)
		}
		if strings.ContainsAny(p.Flags, "RF") {
			v := Event{Packet: n, Source: p.Source, Destination: p.Destination, Flags: p.Flags, Seq: p.Seq, Ack: p.Ack, TTL: p.TTL, Timestamp: p.Timestamp.String(), Classification: "INSUFFICIENT_EVIDENCE", Confidence: "unknown origin", PriorPacket: n - 1}
			for _, f := range tr.List() {
				if f.Transport != "TCP" {
					continue
				}
				src := fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort)
				dst := fmt.Sprintf("[%s]:%d", p.Destination, p.DstPort)
				direction := -1
				if f.Client == src && f.Server == dst {
					direction = 0
				}
				if f.Server == src && f.Client == dst {
					direction = 1
				}
				if direction < 0 {
					continue
				}
				v.StateBefore = f.State
				peer := f.Directions[1-direction]
				if f.Handshake && peer.EffectiveWindow != nil {
					expected := peer.Ack
					v.ExpectedSequence = &expected
					if p.Seq == expected {
						v.Classification = "CONSISTENT_WITH_OBSERVED_RECEIVE_SEQUENCE"
					} else if !tcp.Acceptable(p.Seq, uint32(p.PayloadLength), expected, *peer.EffectiveWindow) {
						v.Classification = "INCONSISTENT_WITH_OBSERVED_WINDOW"
					} else {
						v.Classification = "WITHIN_OBSERVED_WINDOW_ACCEPTANCE_UNKNOWN"
					}
					v.Confidence = "inferred from prior packets; freshness and sender authenticity unproven"
				}
				break
			}
			out.Responses = append(out.Responses, v)
		}
		tr.Add(p)
	}
	for _, f := range tr.List() {
		out.Flows = append(out.Flows, f.Snapshot())
	}
	return out, nil
}
