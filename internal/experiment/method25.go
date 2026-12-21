package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/httpengine"
)

func init() { registerAdvanced(25, method25) }

// method25 owns its HTTP control, research variant and result interpretation.
// The shared HTTP engine owns parsing, framing and all input bounds.
func method25(c Config) (advancedArtifacts, error) {
	baseline, err := httpengine.Case(25, 1)
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := httpengine.Case(25, c.Variant)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "HTTP", Baseline: baseline, Input: input}
	a.Observe = func(report differential.Report) any {
		observations := []any{}
		for _, parser := range report.Results {
			messages, _ := parser.Fields["Messages"].([]httpengine.Message)
			values := []any{}
			for _, msg := range messages {
				values = append(values, map[string]any{"RequestTarget": msg.Target, "URIHost": msg.URIHost, "HeaderHost": msg.HeaderHost, "SelectedAuthority": msg.Host})
			}
			observations = append(observations, map[string]any{"Profile": parser.Profile, "Requests": values, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return observations
	}
	return a, nil
}
