package experiment

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/httpengine"
	"medodpi/internal/protocol/tcpanalysis"
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

func fixtureTime() time.Time         { return time.Unix(1700000000, 0).UTC() }
func timeMillis(i int) time.Duration { return time.Duration(i) * time.Millisecond }

func reconstructedBytes(frames []Fixture) ([]byte, error) {
	pcap, err := fixturesPCAP(frames)
	if err != nil {
		return nil, err
	}
	v, err := tcpanalysis.AnalyzePCAP(pcap)
	if err != nil {
		return nil, err
	}
	for _, f := range v.Flows {
		for _, s := range f.Stream("first") {
			if s.Bytes == 0 && s.Gaps == 0 && !s.Truncated {
				continue
			}
			if s.Gaps > 0 || s.Overlaps > 0 || s.Truncated {
				return nil, fmt.Errorf("incomplete or ambiguous reconstructed stream")
			}
			return hex.DecodeString(strings.ReplaceAll(s.Hex, " ", ""))
		}
	}
	return nil, fmt.Errorf("no reconstructed stream bytes")
}

func decodeTCPFixture(f Fixture) *layers.TCP {
	p := gopacket.NewPacket(f.Bytes, layers.LinkTypeEthernet, gopacket.Default)
	return p.Layer(layers.LayerTypeTCP).(*layers.TCP)
}
func encodeTCPPacket(f Fixture, t *layers.TCP) (Fixture, error) {
	p := gopacket.NewPacket(f.Bytes, layers.LinkTypeEthernet, gopacket.Default)
	ip := p.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	eth := p.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	_ = t.SetNetworkLayerForChecksum(ip)
	b := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, eth, ip, t, gopacket.Payload(t.Payload))
	f.Bytes = append([]byte(nil), b.Bytes()...)
	f.Info.Length = len(f.Bytes)
	f.Info.CaptureLength = len(f.Bytes)
	return f, err
}

func expansionObserve(id, variant int) func(differential.Report) any {
	return func(r differential.Report) any {
		return map[string]any{"Method": id, "SpecimenID": fmt.Sprintf("method-%02d/variant-%02d", id, variant), "Parsers": r.Results, "Endpoint": "See separate endpoint observations; offline parsing establishes no endpoint acceptance"}
	}
}

func checkTCPPackets(r *differential.Result, v tcpanalysis.Report) {
	if len(v.Packets) == 0 {
		r.Error(0, "no TCP packet observations")
	}
	for _, p := range v.Packets {
		if p.Truncated || p.DecodeError {
			r.Error(int(p.Number), "truncated or malformed captured TCP packet")
		}
		for _, message := range p.OptionErrors {
			r.Error(int(p.Number), message)
		}
	}
}

func tcpStreamInterpret(input []byte, profile string, http bool) differential.Result {
	protocol := "TCP"
	if http {
		protocol = "HTTP-STREAM"
	}
	r := differential.NewResult(protocol, profile, "Shared TCP tracker and HTTP parsers", len(input))
	v, err := tcpanalysis.AnalyzePCAP(input)
	if err != nil {
		r.Error(0, err.Error())
		return r
	}
	checkTCPPackets(&r, v)
	if profile != "first-arrival" && profile != "last-arrival" && profile != "packet-local-hypothesis" {
		r.Error(0, "unknown stream profile")
		return r
	}
	policy := "first"
	if profile == "last-arrival" {
		policy = "last"
	}
	streams := []any{}
	normalized := []any{}
	incomplete := false
	for _, f := range v.Flows {
		for _, s := range f.Stream(policy) {
			if s.Bytes == 0 && s.Gaps == 0 && !s.Truncated {
				continue
			}
			entry := map[string]any{"Flow": f.ID, "Stream": s}
			if !http && (s.Gaps > 0 || s.Truncated) {
				normalized = append(normalized, map[string]any{"Gaps": s.Gaps, "Truncated": s.Truncated})
			}
			if s.Gaps > 0 || s.Truncated {
				incomplete = true
				entry["HTTP"] = "INCOMPLETE_STREAM"
			} else {
				raw, e := hex.DecodeString(strings.ReplaceAll(s.Hex, " ", ""))
				if e != nil {
					r.Error(0, e.Error())
					continue
				}
				if http {
					if profile == "packet-local-hypothesis" {
						local := []differential.Result{}
						for _, seg := range f.Directions[s.Direction].Segments {
							local = append(local, httpengine.Analyze(seg.Data, "strict"))
						}
						entry["HTTP"] = local
						normalized = append(normalized, local)
					} else {
						parsed := httpengine.Analyze(raw, "strict")
						entry["HTTP"] = parsed
						normalized = append(normalized, parsed.Normalized)
						if !parsed.Complete || len(parsed.Errors) > 0 {
							incomplete = true
						}
					}
				} else {
					normalized = append(normalized, map[string]any{"Bytes": raw, "Gaps": s.Gaps, "Overlaps": s.Overlaps})
				}
			}
			streams = append(streams, entry)
		}
	}
	r.Fields = map[string]any{"TCP": v, "Streams": streams, "Policy": policy, "Endpoint": "NOT_MEASURED"}
	r.Normalized = normalized
	r.Finish(len(input), len(input))
	r.Complete = r.Complete && !incomplete && len(streams) > 0
	if profile == "packet-local-hypothesis" {
		r.Warnings = append(r.Warnings, "Packet-local HTTP parsing is an intentionally incomplete observer, not a TCP endpoint")
	}
	return r
}

func ethernetIP(ip []byte, ipv6 bool) Fixture {
	kind := layers.EthernetTypeIPv4
	if ipv6 {
		kind = layers.EthernetTypeIPv6
	}
	eth := &layers.Ethernet{SrcMAC: []byte{2, 0, 0, 0, 0, 1}, DstMAC: []byte{2, 0, 0, 0, 0, 2}, EthernetType: kind}
	b := gopacket.NewSerializeBuffer()
	_ = gopacket.SerializeLayers(b, gopacket.SerializeOptions{}, eth, gopacket.Payload(ip))
	raw := append([]byte(nil), b.Bytes()...)
	return Fixture{Bytes: raw, Info: gopacket.CaptureInfo{Timestamp: fixtureTime(), Length: len(raw), CaptureLength: len(raw)}}
}

func streamArtifact(c Config, payload []byte, split int, http bool) (advancedArtifacts, error) {
	c = defaults(c)
	baseline, err := tcpFrames(c, payload, len(payload))
	if err != nil {
		return advancedArtifacts{}, err
	}
	frames, err := tcpFrames(c, payload, split)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "TCP", BaselineFrames: baseline, CandidateFrames: frames, Observe: expansionObserve(c.Method, c.Variant)}
	if http {
		a.Protocol = "HTTP-STREAM"
	}
	switch c.Variant {
	case 2: // arrival ordering differs from sequence ordering
		if len(frames) > 4 {
			frames[3], frames[len(frames)-1] = frames[len(frames)-1], frames[3]
		}
	case 3, 4:
		if len(frames) > 3 {
			frames = append(frames, frames[3])
		}
	case 5:
		if len(frames) > 4 {
			frames = append(frames[:4], frames[5:]...)
		}
	case 6, 7:
		p := common(c)
		p.Payload = bytes.Repeat([]byte("X"), min(8, len(payload)))
		conflict, e := Encode([]Spec{p})
		if e != nil {
			return a, e
		}
		frames = append(frames, conflict...)
	}
	// Captured order, original sequence numbers and raw frames are all retained.
	for i := range frames {
		frames[i].Info.Timestamp = fixtureTime().Add(timeMillis(i))
	}
	a.CandidateFrames = frames
	a.Baseline, err = fixturesPCAP(baseline)
	if err == nil {
		a.Input, err = fixturesPCAP(frames)
	}
	return a, err
}

// reconstructedHTTP only returns an unambiguous complete stream. Socket writes
// demonstrate endpoint request processing, not preservation of packet arrival order.
func reconstructedHTTP(ctx context.Context, c Config, a advancedArtifacts) (*EndpointObservation, *EndpointObservation, error) {
	decode := func(b []byte) ([]byte, error) {
		v, e := tcpanalysis.AnalyzePCAP(b)
		if e != nil {
			return nil, e
		}
		for _, f := range v.Flows {
			for _, s := range f.Stream("first") {
				if s.Bytes > 0 {
					if s.Gaps > 0 || s.Truncated || s.Overlaps > 0 {
						return nil, fmt.Errorf("ambiguous or incomplete stream cannot establish endpoint delivery")
					}
					return hex.DecodeString(strings.ReplaceAll(s.Hex, " ", ""))
				}
			}
		}
		return nil, fmt.Errorf("no request stream")
	}
	baseline, e := decode(a.Baseline)
	if e != nil {
		return nil, nil, e
	}
	input, e := decode(a.Input)
	if e != nil {
		return nil, nil, e
	}
	a.Baseline = baseline
	a.Input = input
	a.Protocol = "HTTP"
	return runLocalEndpoint(ctx, c, a)
}

// AnalyzeTLS remains the framing authority. Sequence legality is a separate
// observation: syntactic record acceptance cannot establish handshake success.
func tlsSequenceObservation(r differential.Report) any {
	out := []any{}
	for _, p := range r.Results {
		records, _ := p.Fields["Records"].([]packet.TLSRecord)
		notes := []string{}
		for _, rec := range records {
			if rec.Type != 22 {
				notes = append(notes, fmt.Sprintf("record %d type %d requires TLS version and handshake state validation", rec.Offset, rec.Type))
			}
		}
		out = append(out, map[string]any{"Profile": p.Profile, "Records": records, "Handshakes": p.Fields["Handshakes"], "StateDiagnostics": notes, "FramingComplete": p.Complete, "HandshakeCompleted": "NOT_ESTABLISHED_BY_PARSER"})
	}
	return out
}
