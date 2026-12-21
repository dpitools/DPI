package experiment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/gopacket/layers"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"sort"
)

type Observation struct {
	Packet                     uint64
	Decision, Reason, Protocol string
	Seq, Ack                   uint32
	Flags                      string
}
type Model struct {
	Name               string
	Observations       []Observation
	Accepted, Rejected int
	StreamHash         string
	Stream             []flow.Stream
	Evidence           string
	Flows              []*flow.Flow
}

func Simulate(fixtures []Fixture, profile string) Model {
	out := Model{Name: profile, Observations: []Observation{}, Evidence: "SIMULATED ONLY: configurable model, not actual endpoint observations"}
	tracker := flow.New()

	for i, f := range fixtures {
		p := packet.Decode(f.Bytes, f.Info, layers.LinkTypeEthernet, uint64(i+1))
		accept, reason := true, "permissive observer"
		if profile == "strict" {
			reason = "checksum and TTL checks; simplified endpoint model"
			if p.Checksum != "valid" {
				accept = false
				reason = "TCP checksum rejected"
			}
			if p.IPChecksum == "invalid" {
				accept = false
				reason = "IPv4 header checksum rejected"
			}
			if p.TTL <= 1 {
				accept = false
				reason = "expires at modeled router"
			}
		}
		if profile == "packet-budget" && i >= 9 {
			accept = false
			reason = "configured nine-packet processing budget (hypothesis)"
		}
		if accept {
			out.Accepted++
			tracker.Add(p)

		} else {
			out.Rejected++
		}
		decision := "accepted"
		if !accept {
			decision = "rejected"
		}
		out.Observations = append(out.Observations, Observation{uint64(i + 1), decision, reason, p.Protocol, p.Seq, p.Ack, p.Flags})
	}
	out.Stream = []flow.Stream{}
	for _, f := range tracker.List() {
		out.Flows = append(out.Flows, f.Snapshot())
		policy := "first"
		if profile == "last-arrival" {
			policy = "last"
		}
		out.Stream = append(out.Stream, f.Stream(policy)...)
	}
	sort.Slice(out.Stream, func(i, j int) bool { return out.Stream[i].Endpoint < out.Stream[j].Endpoint })
	logical := make([]any, 0, len(out.Stream))
	for _, stream := range out.Stream {
		if stream.Bytes > 0 || stream.Gaps > 0 {
			logical = append(logical, []any{stream.Endpoint, stream.SequenceBase, stream.Hex, stream.Gaps, stream.Truncated})
		}
	}
	b, _ := json.Marshal(logical)
	h := sha256.Sum256(b)
	out.StreamHash = hex.EncodeToString(h[:])
	return out
}
func validProfile(p string) bool {
	switch p {
	case "strict", "permissive", "packet-budget", "last-arrival":
		return true
	}
	return false
}
