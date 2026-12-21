package flow

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/tcp"
	"sort"
	"strings"
	"time"
)

type Direction struct {
	Endpoint                                                             string
	Initial, Next                                                        *uint32
	Ack                                                                  uint32
	Window                                                               uint16
	Scale                                                                *uint8
	EffectiveWindow                                                      *uint32
	TSRecent                                                             *uint32
	TimestampOffered                                                     bool
	SYNDataBytes                                                         uint32
	Packets, Bytes, Retransmissions, OutOfOrder, Overlaps, DuplicateACKs uint64
	Truncated                                                            bool
	Segments                                                             []Segment `json:"-"`
	stored                                                               int
	lastAck                                                              uint32
	lastWindow                                                           uint16
	ackSeen, fin                                                         bool
	finSeq                                                               *uint32
}
type Segment struct {
	Seq    uint32
	Data   []byte
	Packet uint64
}
type Flow struct {
	ID, Client, Server, Transport, State, StateEvidence       string
	Start, End                                                time.Time
	Directions                                                [2]Direction
	Packets, Bytes, Resets                                    uint64
	Handshake, HandshakeMissing, WindowNegotiated, SYNACKSeen bool
	SYNACKAcknowledgement                                     uint32
	Protocols                                                 []string
}
type Tracker struct {
	Flows     map[string]*Flow
	current   map[string]string
	Limit     int
	Evictions uint64
	counter   uint64
}

func New() *Tracker {
	return &Tracker{Flows: map[string]*Flow{}, current: map[string]string{}, Limit: 256}
}
func endpoint(ip string, port uint16) string { return fmt.Sprintf("[%s]:%d", ip, port) }
func (t *Tracker) Add(p *packet.Packet) {
	if p.SrcPort == 0 && p.DstPort == 0 {
		return
	}
	transport := "UDP"
	if p.HeaderLength > 0 {
		transport = "TCP"
	}
	src, dst := endpoint(p.Source, p.SrcPort), endpoint(p.Destination, p.DstPort)
	a, b := src, dst
	if a > b {
		a, b = b, a
	}
	key := transport + "|" + a + "|" + b
	f := t.Flows[t.current[key]]
	syn := strings.Contains(p.Flags, "S")
	ack := strings.Contains(p.Flags, "A")
	newSyn := false
	if f != nil && syn && !ack {
		direction := 0
		if src != f.Client {
			direction = 1
		}
		initial := f.Directions[direction].Initial
		// A reverse SYN during an incomplete handshake is simultaneous-open
		// evidence, not automatically a new connection generation.
		newSyn = (initial != nil && *initial != p.Seq) || (initial == nil && (f.Handshake || f.HandshakeMissing)) || f.Resets > 0 || (f.Directions[0].fin && f.Directions[1].fin)
	}
	if f == nil || newSyn || p.Timestamp.Sub(f.End) > 2*time.Minute {
		if len(t.Flows) >= t.Limit {
			var old *Flow
			for _, x := range t.Flows {
				if old == nil || x.End.Before(old.End) {
					old = x
				}
			}
			if old != nil {
				delete(t.Flows, old.ID)
				for k, id := range t.current {
					if id == old.ID {
						delete(t.current, k)
					}
				}
				t.Evictions++
			}
		}
		t.counter++
		hash := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", key, t.counter)))
		id := hex.EncodeToString(hash[:6])
		client, server := src, dst
		if syn && ack {
			client, server = dst, src
		}
		f = &Flow{ID: id, Client: client, Server: server, Transport: transport, Start: p.Timestamp, End: p.Timestamp, State: "UNKNOWN", StateEvidence: "inferred from visible packets; endpoint state not directly available", HandshakeMissing: !(syn && !ack), Protocols: []string{}}
		f.Directions[0].Endpoint = client
		f.Directions[1].Endpoint = server
		t.Flows[id] = f
		t.current[key] = id
	}
	p.FlowID = f.ID
	if p.Timestamp.After(f.End) {
		f.End = p.Timestamp
	}
	if p.Timestamp.Before(f.Start) {
		f.Start = p.Timestamp
	}
	f.Packets++
	f.Bytes += uint64(p.Length)
	found := false
	for _, s := range f.Protocols {
		if s == p.Protocol {
			found = true
		}
	}
	if !found {
		f.Protocols = append(f.Protocols, p.Protocol)
	}
	di := 0
	if src != f.Client {
		di = 1
	}
	d := &f.Directions[di]
	d.Packets++
	d.Bytes += uint64(p.PayloadLength)
	if transport == "UDP" {
		f.State = "DATAGRAM"
		return
	}
	if syn {
		peer := f.Directions[1-di].Initial
		validPeerACK := peer != nil && synAcknowledgement(p.Ack, *peer, f.Directions[1-di].SYNDataBytes)
		validSYN := !ack || peer == nil || validPeerACK
		if validSYN && (d.Initial == nil || !f.Handshake && !f.SYNACKSeen) {
			x := p.Seq
			d.Initial = &x
			d.Scale = p.Scale
			d.TimestampOffered = p.TSval != nil
			d.SYNDataBytes = uint32(p.PayloadLength)
		}
		if ack {
			other := f.Directions[1-di].Initial
			if other != nil && synAcknowledgement(p.Ack, *other, f.Directions[1-di].SYNDataBytes) {
				f.SYNACKSeen = true
				f.SYNACKAcknowledgement = p.Ack
				if !f.Handshake {
					f.State = "SYN-RECEIVED"
				}
			} else {
				p.Analysis = append(p.Analysis, "SYN/ACK does not acknowledge an observed peer SYN")
			}
		} else if !f.Handshake {
			f.State = "SYN-SENT"
		}
	}
	if !strings.ContainsAny(p.Flags, "FR") && !f.Handshake && f.Resets == 0 && !f.Directions[0].fin && !f.Directions[1].fin && ack && !syn && f.SYNACKSeen && di == 0 && f.Directions[0].Initial != nil && f.Directions[1].Initial != nil && synAcknowledgement(p.Ack, *f.Directions[1].Initial, f.Directions[1].SYNDataBytes) && p.Seq == f.SYNACKAcknowledgement {
		f.Handshake = true
		f.HandshakeMissing = false
		f.State = "ESTABLISHED"
	}
	f.WindowNegotiated = f.SYNACKSeen && f.Directions[0].Initial != nil && f.Directions[1].Initial != nil && f.Directions[0].Scale != nil && f.Directions[1].Scale != nil
	d.Window = p.Window
	d.Ack = p.Ack
	d.EffectiveWindow = nil
	if syn {
		x := uint32(p.Window)
		d.EffectiveWindow = &x
	} else if f.WindowNegotiated && *d.Scale <= 14 {
		x := uint32(p.Window) << *d.Scale
		d.EffectiveWindow = &x
	} else if !f.WindowNegotiated && f.Directions[0].Initial != nil && f.Directions[1].Initial != nil {
		x := uint32(p.Window)
		d.EffectiveWindow = &x
	}
	if ack && !syn && p.PayloadLength == 0 && !strings.ContainsAny(p.Flags, "FR") && d.ackSeen && d.lastAck == p.Ack && d.lastWindow == p.Window {
		d.DuplicateACKs++
		p.Analysis = append(p.Analysis, "duplicate ACK inferred")
	}
	if ack {
		d.lastAck = p.Ack
		d.lastWindow = p.Window
		d.ackSeen = true
	}
	if p.TSval != nil {
		v := *p.TSval
		if d.TSRecent != nil && tcp.Stale(v, *d.TSRecent) {
			p.Analysis = append(p.Analysis, "older timestamp; PAWS rejection not established")
		} else {
			d.TSRecent = &v
		}
	}
	start := p.Seq
	if syn {
		start++
	}
	next := tcp.Next(p.Seq, p.PayloadLength, syn, strings.Contains(p.Flags, "F"))
	if p.PayloadLength > 0 {
		overlapped := false
		for _, s := range d.Segments {
			if tcp.Before(start, s.Seq+uint32(len(s.Data))) && tcp.Before(s.Seq, start+uint32(len(p.Payload))) {
				d.Overlaps++
				overlapped = true
				break
			}
		}
		if overlapped {
			d.Retransmissions++
			p.Analysis = append(p.Analysis, "retransmission / overlap inferred from previously observed bytes")
		} else if d.Next != nil && start != *d.Next {
			d.OutOfOrder++
			p.Analysis = append(p.Analysis, "out-of-order or capture gap (not previously observed bytes)")
		}
		if d.stored+len(p.Payload) <= 128*1024 && len(d.Segments) < 2048 {
			d.Segments = append(d.Segments, Segment{start, append([]byte(nil), p.Payload...), p.Number})
			d.stored += len(p.Payload)
		} else {
			d.Truncated = true
		}
		if p.Truncated {
			d.Truncated = true
		}
	}
	if d.Next == nil || ((syn || p.PayloadLength > 0 || strings.Contains(p.Flags, "F")) && tcp.After(next, *d.Next)) {
		x := next
		d.Next = &x
	}
	if strings.Contains(p.Flags, "F") {
		d.fin = true
		if d.finSeq == nil {
			x := start + uint32(p.PayloadLength)
			d.finSeq = &x
		}
		if di == 0 {
			f.State = "FIN-WAIT-1 (inferred)"
		} else {
			f.State = "CLOSE-WAIT (inferred)"
		}
	}
	if f.Directions[0].fin && f.Directions[1].fin {
		f.State = "CLOSING (inferred)"
	}
	if strings.Contains(p.Flags, "R") {
		f.Resets++
		f.State = "RST OBSERVED (acceptance unknown)"
	}
}

// A SYN consumes one sequence number; acknowledgement may additionally cover
// a prefix of SYN data. This is byte-acknowledgement evidence, not app delivery.
func synAcknowledgement(ack, initial, data uint32) bool {
	base := initial + 1
	return ack == base || (tcp.After(ack, base) && !tcp.After(ack, base+data))
}

// Snapshot owns its slices so API serialization and reassembly can run after
// releasing the capture lock. Stored payload buffers are immutable.
func (f *Flow) Snapshot() *Flow {
	v := f.SnapshotHeaders()
	v.CloneSegmentData()
	return v
}

// SnapshotHeaders copies flow metadata and the segment index while leaving
// immutable payload buffers shared. A caller can release its tracker lock
// after this copy, then detach payloads outside the critical section.
func (f *Flow) SnapshotHeaders() *Flow {
	v := *f
	v.Protocols = append([]string{}, f.Protocols...)
	for i := range v.Directions {
		d := &v.Directions[i]
		d.Initial = cloneValue(f.Directions[i].Initial)
		d.Next = cloneValue(f.Directions[i].Next)
		d.Scale = cloneValue(f.Directions[i].Scale)
		d.EffectiveWindow = cloneValue(f.Directions[i].EffectiveWindow)
		d.TSRecent = cloneValue(f.Directions[i].TSRecent)
		d.finSeq = cloneValue(f.Directions[i].finSeq)
		d.Segments = make([]Segment, len(f.Directions[i].Segments))
		copy(d.Segments, f.Directions[i].Segments)
	}
	return &v
}

func (f *Flow) CloneSegmentData() {
	for i := range f.Directions {
		for j := range f.Directions[i].Segments {
			f.Directions[i].Segments[j].Data = append([]byte(nil), f.Directions[i].Segments[j].Data...)
		}
	}
}

func cloneValue[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
func (t *Tracker) List() []*Flow {
	out := make([]*Flow, 0, len(t.Flows))
	for _, f := range t.Flows {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].End.After(out[j].End) })
	return out
}

type Stream struct {
	Direction                       int
	Endpoint, Text, Hex, Confidence string
	Bytes, Gaps, Overlaps           int
	Truncated                       bool
	SequenceBase                    uint32
}

func (f *Flow) Stream(policy string) []Stream {
	out := []Stream{}
	for dir, d := range f.Directions {
		s := Stream{Direction: dir, Endpoint: d.Endpoint, Truncated: d.Truncated, Confidence: "Observed bytes, policy-dependent; encrypted traffic remains encrypted"}
		if len(d.Segments) == 0 && (d.Initial == nil || d.finSeq == nil) {
			out = append(out, s)
			continue
		}
		var base uint32
		if len(d.Segments) > 0 {
			base = d.Segments[0].Seq
		}
		for _, p := range d.Segments {
			if tcp.Before(p.Seq, base) {
				base = p.Seq
			}
		}
		if d.Initial != nil {
			base = *d.Initial + 1
		}
		s.SequenceBase = base
		values := map[int64]byte{}
		var maximum int64
		// An observed FIN identifies a sequence-space end even when the last
		// data segment was not captured. Preserve that missing range rather
		// than presenting the observed prefix as an entire stream.
		if d.finSeq != nil {
			end := int64(int32(*d.finSeq - base))
			if end < 0 || end > 1024*1024 {
				s.Truncated = true
			} else {
				maximum = end
			}
		}
		for _, p := range d.Segments {
			pos := int64(int32(p.Seq - base))
			if pos < 0 || pos > 1024*1024 {
				s.Truncated = true
				continue
			}
			for i, b := range p.Data {
				at := pos + int64(i)
				if at >= 1024*1024 {
					s.Truncated = true
					break
				}
				_, exists := values[at]
				if exists {
					s.Overlaps++
				}
				if !exists || policy == "last" {
					values[at] = b
				}
				if at+1 > maximum {
					maximum = at + 1
				}
			}
		}
		var text, hexout strings.Builder
		gap := false
		for i := int64(0); i < maximum; i++ {
			b, ok := values[i]
			if !ok {
				if !gap {
					text.WriteString("\n[CAPTURE GAP]\n")
					s.Gaps++
				}
				gap = true
				continue
			}
			gap = false
			s.Bytes++
			if b >= 32 && b < 127 || b == 10 || b == 13 || b == 9 {
				text.WriteByte(b)
			} else {
				text.WriteByte('.')
			}
			fmt.Fprintf(&hexout, "%02x ", b)
		}
		s.Text = text.String()
		s.Hex = hexout.String()
		out = append(out, s)
	}
	return out
}
