package experiment

import (
	"medodpi/internal/packet"
)

func negativeSessionID() map[string]any {
	ok := true
	for _, session := range [][]byte{nil, make([]byte, 32)} {
		h := ClientHelloFixture(session)
		record := append([]byte{22, 3, 3, byte(len(h) >> 8), byte(len(h))}, h...)
		fields, warnings := packet.TLS(record, 0)
		found := false
		for _, f := range fields {
			if f.Name == "Visible SNI" && f.Value == "example.test" {
				found = true
			}
		}
		ok = ok && found && len(warnings) == 0
	}
	return negativeResult("Fake TLS Session ID claim", "Changing a valid Session ID from zero to 32 bytes leaves the separately encoded SNI visible to the parser.", ok)
}
