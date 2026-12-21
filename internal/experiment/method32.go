package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/quicengine"
)

func init() { registerAdvanced(32, method32) }
func method32(c Config) (advancedArtifacts, error) {
	baseline, err := quicBaseline()
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := quicengine.Case(32, c.Variant)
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
			out = append(out, map[string]any{"Profile": parser.Profile, "CryptoRanges": v.Crypto.Ranges, "MissingRanges": v.Crypto.Missing, "ContiguousBytes": v.Crypto.ContiguousBytes, "Errors": v.Errors, "Complete": v.Complete})
		}
		return out
	}
	return a, nil
}
