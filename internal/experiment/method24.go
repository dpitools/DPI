package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/httpengine"
)

func init() { registerAdvanced(24, method24) }

// method24 owns its HTTP control, research variant and result interpretation.
// The shared HTTP engine owns parsing, framing and all input bounds.
func method24(c Config) (advancedArtifacts, error) {
	baseline, err := httpengine.Case(24, 1)
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := httpengine.Case(24, c.Variant)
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
				values = append(values, map[string]any{"Framing": msg.Framing, "Start": msg.Start, "HeaderEnd": msg.HeaderEnd, "End": msg.End, "BodyBytes": msg.BodyBytes, "DuplicateHeaders": msg.DuplicateHeaders})
			}
			observations = append(observations, map[string]any{"Profile": parser.Profile, "Requests": values, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return observations
	}
	return a, nil
}
