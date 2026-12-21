package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/httpengine"
)

func init() { registerAdvanced(28, method28) }

// method28 owns its HTTP control, research variant and result interpretation.
// The shared HTTP engine owns parsing, framing and all input bounds.
func method28(c Config) (advancedArtifacts, error) {
	baseline, err := httpengine.Case(28, 1)
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := httpengine.Case(28, c.Variant)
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
				values = append(values, map[string]any{"Method": msg.Method, "Version": msg.Version, "HeaderEnd": msg.HeaderEnd, "End": msg.End, "Headers": msg.Headers})
			}
			observations = append(observations, map[string]any{"Profile": parser.Profile, "Requests": values, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return observations
	}
	return a, nil
}
