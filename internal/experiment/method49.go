package experiment

import "encoding/binary"

func init() { registerAdvanced(49, method49) }

func ipv6Packet(next byte, payload []byte) []byte {
	b := make([]byte, 40)
	b[0] = 0x60
	b[6] = next
	b[7] = 64
	b[23] = 1
	b[39] = 2
	binary.BigEndian.PutUint16(b[4:], uint16(len(payload)))
	return append(b, payload...)
}

func method49(c Config) (advancedArtifacts, error) {
	udp := []byte{0x9c, 0x40, 0, 53, 0, 8, 0, 0}
	base := ethernetIP(ipv6Packet(17, udp), true)
	var raw []byte
	switch c.Variant {
	case 0:
		raw = ipv6Packet(17, udp)
	case 1:
		raw = ipv6Packet(0, append([]byte{60, 0, 0, 0, 0, 0, 0, 0, 17, 0, 0, 0, 0, 0, 0, 0}, udp...))
	case 2:
		raw = ipv6Packet(60, append([]byte{17, 0, 0, 0, 0, 0, 0, 0}, udp...))
	case 3:
		raw = ipv6Packet(0, append([]byte{17, 0, 0, 0, 0, 0, 0, 0}, udp...))
	case 4, 5:
		raw = ipFragment(udp, 0, c.Variant == 4, true).Bytes[14:]
	case 6:
		raw = ipv6Packet(43, append([]byte{60, 0, 0, 0, 0, 0, 0, 0, 17, 0, 0, 0, 0, 0, 0, 0}, udp...))
	case 7:
		raw = ipv6Packet(253, udp)
	case 8:
		raw = ipv6Packet(60, []byte{17, 255, 0, 0, 0, 0, 0, 0})
	case 9:
		raw = ipv6Packet(60, []byte{17, 0, 0})
	case 10:
		raw = ipv6Packet(60, append([]byte{0, 0, 0, 0, 0, 0, 0, 0, 17, 0, 0, 0, 0, 0, 0, 0}, udp...))
	}
	a := advancedArtifacts{Protocol: "IPV6", BaselineFrames: []Fixture{base}, CandidateFrames: []Fixture{ethernetIP(raw, true)}, Observe: expansionObserve(49, c.Variant)}
	var err error
	a.Baseline, err = fixturesPCAP(a.BaselineFrames)
	if err == nil {
		a.Input, err = fixturesPCAP(a.CandidateFrames)
	}
	return a, err
}
