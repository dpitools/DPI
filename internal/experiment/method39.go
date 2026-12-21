package experiment

import (
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
)

func init() { registerAdvanced(39, method39) }
func method39(c Config) (advancedArtifacts, error) {
	padding := 0
	a, hello, err := tlsArtifact(c, padding)
	if err != nil {
		return a, err
	}
	parsed, err := packet.ParseClientHello(hello[4:], 4)
	if err != nil {
		return a, err
	}
	split := 0
	for _, field := range parsed.Fields {
		if field.Name == "Visible SNI" {
			split = field.Offset + max(1, field.Length/2)
			if c.Variant == 1 {
				split = field.Offset
			}
			if c.Variant == 2 {
				split = field.Offset + field.Length
			}
			break
		}
	}
	if split == 0 {
		return a, fmt.Errorf("ClientHello has no visible SNI boundary")
	}
	a.Input = tlsRecords(hello, split, false)
	if c.Variant == 3 {
		a.Input = tlsRecords(hello, 0, false)
	}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "VisibleSNI": parser.Fields["ClientHellos"], "RecordBoundaries": parser.Boundaries, "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
