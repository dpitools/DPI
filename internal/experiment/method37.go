package experiment

import (
	"medodpi/internal/protocol/differential"
)

func init() { registerAdvanced(37, method37) }
func method37(c Config) (advancedArtifacts, error) {
	padding := 0
	a, hello, err := tlsArtifact(c, padding)
	if err != nil {
		return a, err
	}
	segment := c.SegmentSize
	split := 0
	if c.Variant%2 == 1 {
		split = 2
	} else if segment == 0 {
		segment = 2
	}
	if c.Variant == 2 {
		split = 0
		segment = 1460
	}
	if c.Variant == 3 {
		split = 1
	}
	a.Input = tlsRecords(hello, split, false)
	a.SegmentSize = segment
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "RecordBoundaries": parser.Boundaries, "CrossRecordHandshakes": parser.Fields["Handshakes"], "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
