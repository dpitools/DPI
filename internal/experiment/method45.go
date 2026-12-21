package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/quicengine"
)

func init() { registerAdvanced(45, method45) }
func method45(c Config) (advancedArtifacts, error) {
	baseline, err := quicBaseline()
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := quicengine.Case(45, c.Variant)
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
			out = append(out, map[string]any{"Profile": parser.Profile, "ProtectedAndAuthenticatedHeaders": v.Headers, "Authenticated": v.Authenticated, "Conformant": v.Accepted, "Errors": v.Errors, "Complete": v.Complete})
		}
		return out
	}
	return a, nil
}
