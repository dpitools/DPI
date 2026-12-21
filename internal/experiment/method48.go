package experiment

import (
	"encoding/binary"
)

func init() { registerAdvanced(48, method48) }

func method48(c Config) (advancedArtifacts, error) {
	ipv6 := c.Protocol == "ipv6"
	payload := []byte("0123456789abcdefghijklmnopqrstuv")
	control := ipFragment(payload, 0, false, ipv6)
	fragments := []Fixture{ipFragment(payload[:16], 0, true, ipv6), ipFragment(payload[16:], 16, false, ipv6)}
	switch c.Variant {
	case 0:
		fragments = []Fixture{control}
	case 2:
		fragments[0], fragments[1] = fragments[1], fragments[0]
	case 3:
		fragments = append(fragments, fragments[0])
	case 4:
		fragments = fragments[:1]
	case 5:
		end := 14 + 20 + 5
		if ipv6 {
			end = 14 + 40 + 8 + 5
		}
		fragments[1].Bytes = fragments[1].Bytes[:end]
		fragments[1].Info.CaptureLength = len(fragments[1].Bytes)
	case 6:
		fragments[0] = ipFragment(payload[:15], 0, true, ipv6)
	case 7:
		fragments[1] = ipFragment([]byte("CONFLICTING_FRAGMENT_DATA"), 8, false, ipv6)
	case 8:
		fragments[1].Info.Timestamp = fixtureTime().Add(31 * 1000000000)
	case 9:
		ipv6 = !ipv6
		control = ipFragment(payload, 0, false, ipv6)
		fragments = []Fixture{ipFragment(payload[:16], 0, true, ipv6), ipFragment(payload[16:], 16, false, ipv6)}
	}
	a := advancedArtifacts{Protocol: "IP", BaselineFrames: []Fixture{control}, CandidateFrames: fragments, Observe: expansionObserve(48, c.Variant)}
	var err error
	a.Baseline, err = fixturesPCAP(a.BaselineFrames)
	if err == nil {
		a.Input, err = fixturesPCAP(fragments)
	}
	return a, err
}

func ipFragment(payload []byte, offset int, more, ipv6 bool) Fixture {
	if ipv6 {
		raw := ipv6Packet(44, make([]byte, 8))
		raw = append(raw, payload...)
		binary.BigEndian.PutUint16(raw[4:], uint16(len(raw)-40))
		raw[40] = 17
		bits := uint16(offset/8) << 3
		if more {
			bits |= 1
		}
		binary.BigEndian.PutUint16(raw[42:], bits)
		binary.BigEndian.PutUint32(raw[44:], 73)
		return ethernetIP(raw, true)
	}
	raw := make([]byte, 20)
	raw[0] = 0x45
	raw[8] = 64
	raw[9] = 17
	copy(raw[12:], []byte{10, 0, 0, 1, 10, 0, 0, 2})
	binary.BigEndian.PutUint16(raw[2:], uint16(20+len(payload)))
	binary.BigEndian.PutUint16(raw[4:], 73)
	bits := uint16(offset / 8)
	if more {
		bits |= 0x2000
	}
	binary.BigEndian.PutUint16(raw[6:], bits)
	binary.BigEndian.PutUint16(raw[10:], ipChecksum(raw))
	return ethernetIP(append(raw, payload...), false)
}

func ipChecksum(b []byte) uint16 {
	var s uint32
	for i := 0; i+1 < len(b); i += 2 {
		s += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 != 0 {
		s += uint32(b[len(b)-1]) << 8
	}
	for s>>16 != 0 {
		s = (s & 65535) + (s >> 16)
	}
	return ^uint16(s)
}
