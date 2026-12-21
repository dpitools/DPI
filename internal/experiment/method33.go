package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/quicengine"
)

func init() { registerAdvanced(33, method33) }
func method33(c Config) (advancedArtifacts, error) {
	baseline, err := quicBaseline()
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := quicengine.Case(33, c.Variant)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "QUIC", Baseline: baseline, Input: input}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			v, ok := parser.Fields["Analysis"].(quicengine.Result)
			if !ok {
				continue
			}
			out = append(out, map[string]any{"Profile": parser.Profile, "HandshakeCount": len(v.Handshakes), "Handshakes": v.Handshakes, "Errors": v.Errors, "Complete": v.Complete})
		}
		return out
	}
	return a, nil
}
