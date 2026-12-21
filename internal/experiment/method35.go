package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/tcpanalysis"
	"time"
)

func init() { registerAdvanced(35, method35) }

// method35 classifies incoming responses against prior observed state. It
// never labels a response forged or installs a live drop rule without evidence.
func method35(c Config) (advancedArtifacts, error) {
	a := advancedArtifacts{Protocol: "TCP"}
	var err error
	a.BaselineFrames, err = Baseline(c)
	if err != nil {
		return a, err
	}
	p := Spec{Seq: c.Ack, Ack: c.Seq + uint32(len(c.Payload)), Flags: "RA", Window: c.Window, TTL: 64, Server: true}
	if c.Variant%3 == 1 {
		p.Seq += 1 << 20
	}
	if c.Variant%3 == 2 {
		p.Flags = "FA"
	}
	extra, err := Encode([]Spec{p})
	if err != nil {
		return a, err
	}
	extra[0].Info.Timestamp = a.BaselineFrames[len(a.BaselineFrames)-1].Info.Timestamp.Add(time.Millisecond)
	a.CandidateFrames = append(append([]Fixture{}, a.BaselineFrames...), extra...)
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			if v, ok := parser.Fields["Analysis"].(tcpanalysis.Report); ok {
				out = append(out, map[string]any{"PassiveResponses": v.Responses, "EndpointConfirmed": false, "Suppression": "NOT_EXECUTED", "Origin": "INCONCLUSIVE", "SelectiveSuppressionModel": modelSelectiveClosure(v)})
			}
		}
		return out
	}
	return a, nil
}

// Decisions are offline hypotheses; no filter is installed and origin is unknown.
func modelSelectiveClosure(v tcpanalysis.Report) []map[string]any {
	decisions := []map[string]any{}
	for _, event := range v.Responses {
		decision := "PRESERVE_NORMAL_TEARDOWN"
		if event.Classification == "INCONSISTENT_WITH_OBSERVED_WINDOW" {
			decision = "SUSPECTED_EVENT_WOULD_SUPPRESS_IN_ISOLATED_MODEL"
		}
		if event.Classification == "INSUFFICIENT_EVIDENCE" {
			decision = "INCONCLUSIVE_PRESERVE"
		}
		decisions = append(decisions, map[string]any{"Packet": event.Packet, "Decision": decision, "Applied": false, "EndpointConfirmed": false})
	}
	return decisions
}
