package experiment

import (
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/dnsengine"
)

func init() { registerAdvanced(44, method44) }
func method44(c Config) (advancedArtifacts, error) {
	baseline, err := dnsengine.Case(44, 1)
	if err != nil {
		return advancedArtifacts{}, err
	}
	input, err := dnsengine.Case(44, c.Variant)
	if err != nil {
		return advancedArtifacts{}, err
	}
	a := advancedArtifacts{Protocol: "DNS", Baseline: baseline, Input: input}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			messages, _ := parser.Fields["Messages"].([]dnsengine.Message)
			details := []any{}
			for _, msg := range messages {
				details = append(details, map[string]any{"DeclaredQDCOUNT": msg.Header.Questions, "ParsedQuestions": len(msg.Questions), "Questions": msg.Questions})
			}
			out = append(out, map[string]any{"Profile": parser.Profile, "Messages": details, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
