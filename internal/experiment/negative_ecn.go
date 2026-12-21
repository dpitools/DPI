package experiment

import (
	"bytes"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
	"strings"
)

func negativeECN() map[string]any {
	c := defaults(Config{})
	s := common(c)
	s.Flags = "PAEC"
	f, e := Encode([]Spec{s})
	ok := e == nil
	if ok {
		p := packet.Decode(f[0].Bytes, f[0].Info, layers.LinkTypeEthernet, 1)
		ok = bytes.Equal(p.Payload, []byte(c.Payload)) && strings.Contains(p.Flags, "E") && strings.Contains(p.Flags, "C") && p.Checksum == "valid"
	}
	return negativeResult("ECE/CWR special DPI bypass claim", "ECN flag variation preserves the payload and valid checksum; it does not conceal application bytes.", ok)
}
