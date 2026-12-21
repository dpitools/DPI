package experiment

import (
	"encoding/binary"
	"github.com/google/gopacket/layers"
)

// Timestamp value/echo stay constant while option order and alignment vary.
func timestampLayout(c Config, style int) []layers.TCPOption {
	data := make([]byte, 8)
	binary.BigEndian.PutUint32(data, c.TSval)
	binary.BigEndian.PutUint32(data[4:], c.TSval-1)
	ts := layers.TCPOption{OptionType: 8, OptionLength: 10, OptionData: data}
	nop := layers.TCPOption{OptionType: 1}
	mss := mssOption(1460)
	if c.Method == 5 {
		mss = layers.TCPOption{OptionType: 254, OptionLength: 4, OptionData: []byte{0, 0}}
	}
	switch style {
	case 0:
		return []layers.TCPOption{nop, nop, ts, mss}
	case 1:
		return []layers.TCPOption{mss, nop, ts, nop}
	case 2:
		return []layers.TCPOption{ts, mss, nop, nop}
	default:
		return []layers.TCPOption{{OptionType: 8, OptionLength: 11, OptionData: append(data, 0)}}
	}
}

func optionOrderObservation(r *ScenarioReport) any {
	packets := []any{}
	for _, p := range r.TCP.Packets {
		packets = append(packets, map[string]any{"Packet": p.Number, "Flags": p.Flags, "ACK": p.Ack, "TSval": p.TSval, "TSecr": p.TSecr, "OrderedOptions": p.TCPOptions, "OptionErrors": p.OptionErrors, "ClientStateEvidence": r.TCP.Evidence})
	}
	return map[string]any{"PacketObservations": packets, "Endpoint": unsupportedTCPEndpoint(), "Comparison": "Option ordering is a subtest; no endpoint disagreement is inferred from a byte offset change"}
}
