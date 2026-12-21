package experiment

import (
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
)

func negativeTFO() map[string]any {
	ok := true
	for _, cookie := range [][]byte{{1}, {1, 2, 3, 4}} {
		s := common(defaults(Config{}))
		s.Flags = "S"
		s.Options = []layers.TCPOption{{OptionType: layers.TCPOptionKind(34), OptionLength: uint8(len(cookie) + 2), OptionData: cookie}}
		frames, e := Encode([]Spec{s})
		if e != nil {
			ok = false
			continue
		}
		p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
		ok = ok && p.Checksum == "valid" && p.HeaderLength > 20
	}
	return negativeResult("TCP Fast Open cookie manipulation claim", "One-byte and four-byte cookie specimens serialize with valid TCP checksums. A one-byte cookie is outside the 4?16-byte cookie range; server fallback remains unmeasured.", ok)
}
