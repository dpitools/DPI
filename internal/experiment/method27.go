package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/httpengine"
)

func init() { registerAdvanced(27, method27) }

// method27 owns its HTTP control, research variant and result interpretation.
// The shared HTTP engine owns parsing, framing and all input bounds.
func method27(c Config) (advancedArtifacts, error) {
	baseline, err := httpengine.Case(27, 0)
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := httpengine.Case(27, c.Variant)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "HTTP", Baseline: baseline, Input: input}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "Protocol": parser.Protocol, "Frames": parser.Fields["Frames"], "Boundaries": parser.Boundaries, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
