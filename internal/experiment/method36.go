package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/tcpanalysis"
)

func init() { registerAdvanced(36, method36) }

// method36 schedules a repeated SYN/changed-ISN/SYN sequence, independently
// of method08's single false-SYN insertion and pre-handshake scheduling.
func method36(c Config) (advancedArtifacts, error) {
	a := advancedArtifacts{Protocol: "TCP"}
	var err error
	a.BaselineFrames, err = Baseline(c)
	if err != nil {
		return a, err
	}
	specs := []Spec{{Seq: c.Seq - 1, Flags: "S", Window: c.Window, TTL: 64}, {Seq: c.Seq + 1000, Flags: "S", Window: c.Window, TTL: 64}, {Seq: c.Seq - 1, Flags: "S", Window: c.Window, TTL: 64}, server(c)}
	if c.Variant == 1 {
		specs[1].Seq = c.Seq - 1
	}
	if c.Variant == 2 {
		specs[0], specs[1] = specs[1], specs[0]
	}
	ack := common(c)
	ack.Payload = nil
	ack.Flags = "A"
	specs = append(specs, ack, common(c))
	a.CandidateFrames, err = Encode(specs)
	if c.Variant == 3 {
		a.CandidateFrames = append([]Fixture(nil), a.BaselineFrames...)
	}
	if err != nil {
		return a, err
	}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			if v, ok := parser.Fields["Analysis"].(tcpanalysis.Report); ok {
				out = append(out, map[string]any{"ObservedSYNSequences": v.SYNSequences, "FlowGenerations": v.Flows})
			}
		}
		return out
	}
	return a, nil
}
