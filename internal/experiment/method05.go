package experiment

import (
	"encoding/binary"
	"github.com/google/gopacket/layers"
)

func init() {
	registerBuilder(5, method05)
	scenarioObservers[5] = func(c Config, r *ScenarioReport) any { return optionOrderObservation(r) }
}
func method05(c Config) []Spec {
	p := common(c)
	b := make([]byte, 8)
	v := c.TSval - 10000
	switch c.Variant {
	case 1:
		v = c.TSval + 1
	case 2:
		v = c.TSval
	case 3:
		v = 0xffffffff
	case 4:
		v = c.TSval + (1 << 31)
	case 6:
		p.Options = nil
		return []Spec{p}
	}
	binary.BigEndian.PutUint32(b, v)
	p.Options = []layers.TCPOption{{OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: b}}
	if c.Variant >= 7 {
		p.Options = timestampLayout(c, c.Variant-7)
	}
	return []Spec{p}
}
