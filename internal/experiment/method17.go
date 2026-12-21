package experiment

import "github.com/google/gopacket/layers"

func init() { registerBuilder(17, method17) }
func method17(c Config) []Spec {
	p := server(c)
	p.Window = 10
	p.Options = []layers.TCPOption{{OptionType: layers.TCPOptionKindMSS, OptionLength: 4, OptionData: []byte{5, 180}}}
	return []Spec{p}
}
