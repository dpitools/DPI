package experiment

import (
	"encoding/binary"
	"medodpi/internal/protocol/differential"
)

func init() { registerAdvanced(38, method38) }
func method38(c Config) (advancedArtifacts, error) {
	padding := 0
	a, hello, err := tlsArtifact(c, padding)
	if err != nil {
		return a, err
	}
	a.Input = tlsRecords(hello, min(16, len(hello)), true)
	if c.Variant == 1 {
		a.Input = tlsRecords(hello, min(16, len(hello)), false)
	}
	if c.Variant == 2 {
		for pos := 0; pos+5 <= len(a.Input); {
			a.Input[pos+2] = 1
			n := int(a.Input[pos+3])<<8 | int(a.Input[pos+4])
			pos += 5 + n
		}
	}
	if c.Variant >= 3 {
		hello = append([]byte(nil), hello...)
		switch c.Variant {
		case 3:
			hello[4] = 3
			hello[5] = 1
		case 4, 5:
			version := uint16(0x0304)
			if c.Variant == 5 {
				version = 0x7f17
			}
			hello = append(hello, 0, 43, 0, 3, 2, byte(version>>8), byte(version))
			n := len(hello) - 4
			hello[1] = byte(n >> 16)
			hello[2] = byte(n >> 8)
			hello[3] = byte(n)
			binary.BigEndian.PutUint16(hello[45:], uint16(len(hello)-47))
		case 6:
			hello[4] = 0x7f
			hello[5] = 0xff
		}
		a.Input = tlsRecords(hello, 0, false)
	}
	a.Observe = func(report differential.Report) any {
		out := []any{}
		for _, parser := range report.Results {
			out = append(out, map[string]any{"Profile": parser.Profile, "RecordVersionsAndLengths": parser.Fields["Records"], "HandshakeVersionFields": parser.Fields["Handshakes"], "Errors": parser.Errors, "Complete": parser.Complete})
		}
		return out
	}
	return a, nil
}
