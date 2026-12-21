package experiment

import "github.com/google/gopacket/layers"

func init() { registerBuilder(4, method04) }
func method04(c Config) []Spec {
	p := common(c)
	p.Options = []layers.TCPOption{{OptionType: layers.TCPOptionKind(19), OptionLength: 18, OptionData: make([]byte, 16)}}
	if c.Variant == 1 {
		p.Options = nil
	}
	if c.Variant == 2 {
		p.Options[0].OptionData = make([]byte, 4)
		p.Options[0].OptionLength = 6
	}
	if c.Variant == 3 {
		p.Options[0].OptionData = make([]byte, 18)
		p.Options[0].OptionLength = 20
	}
	return []Spec{p}
}
