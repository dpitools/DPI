package experiment

import (
	"medodpi/internal/protocol/differential"
)

func init() { registerAdvanced(40, method40) }
func method40(c Config) (advancedArtifacts, error) {
	padding := c.Padding
	if padding == 0 {
		padding = (c.Variant + 1) * 4096
	}
	a, hello, err := tlsArtifact(c, padding)
	if err != nil {
		return a, err
	}
	a.Input = tlsRecords(hello, 0, false)
	if a.SegmentSize == 0 {
		a.SegmentSize = 1460
	}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "InputBytes": report.InputBytes, "HelloExtensionsAndPadding": parser.Fields["ClientHellos"], "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
