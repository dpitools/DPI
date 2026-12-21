package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/recognizer"
)

func init() { registerAdvanced(41, method41) }
func method41(c Config) (advancedArtifacts, error) {
	input, err := recognizer.Case(41, c.Variant)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "RECOGNITION", Baseline: []byte("SSH-2.0-MedoDPI-RESEARCH\r\n"), Input: input}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "InitialProtocol": parser.Fields["InitialProtocol"], "FinalProtocol": parser.Fields["FinalProtocol"], "TransitionOffset": parser.Fields["TransitionOffset"], "Allowlisted": parser.Fields["Allowlisted"], "Endpoint": "NOT_MEASURED"})
		}
		return out
	}
	return a, nil
}
