package experiment

import "encoding/binary"

func init() { registerAdvanced(50, method50) }

func method50(c Config) (advancedArtifacts, error) {
	ipv6 := c.Protocol == "ipv6" || c.Variant == 1
	makePacket := func() Fixture {
		fs, _ := udpFrames([]byte("UDP_CONTROL"), 53)
		if !ipv6 {
			return fs[0]
		}
		length := int(binary.BigEndian.Uint16(fs[0].Bytes[38:]))
		udp := append([]byte(nil), fs[0].Bytes[34:34+length]...)
		udp[6] = 0
		udp[7] = 0
		raw := ipv6Packet(17, udp)
		pseudo := append([]byte(nil), raw[8:40]...)
		pseudo = append(pseudo, 0, 0, 0, byte(len(udp)), 0, 0, 0, 17)
		binary.BigEndian.PutUint16(raw[46:], ipChecksum(append(pseudo, udp...)))
		return ethernetIP(raw, true)
	}
	base := makePacket()
	candidate := makePacket()
	at := 34
	if ipv6 {
		at = 54
	}
	b := candidate.Bytes
	switch c.Variant {
	case 2:
		binary.BigEndian.PutUint16(b[at+4:], 8)
		b[at+6] = 0
		b[at+7] = 0
		var pseudo []byte
		if ipv6 {
			pseudo = append(pseudo, b[22:54]...)
			pseudo = append(pseudo, 0, 0, 0, 8, 0, 0, 0, 17)
		} else {
			pseudo = append(pseudo, b[26:34]...)
			pseudo = append(pseudo, 0, 17, 0, 8)
		}
		binary.BigEndian.PutUint16(b[at+6:], ipChecksum(append(pseudo, b[at:at+8]...)))
	case 3:
		binary.BigEndian.PutUint16(b[at+4:], 128)
	case 4, 5:
		b = b[:at+10]
		candidate.Info.CaptureLength = len(b)
	case 6:
		b = append(b, []byte("PADDING")...) // outside declared IP boundary, not UDP payload
	case 7:
		b[at+6] ^= 0xff
	case 8:
		binary.BigEndian.PutUint16(b[at+4:], 0)
	case 9:
		binary.BigEndian.PutUint16(b[at+4:], 7)
	case 10:
		b[at+6] = 0
		b[at+7] = 0
	}
	candidate.Bytes = b
	if c.Variant == 6 {
		candidate.Info.Length = len(b)
		candidate.Info.CaptureLength = len(b)
	}
	a := advancedArtifacts{Protocol: "UDP", BaselineFrames: []Fixture{base}, CandidateFrames: []Fixture{candidate}, Observe: expansionObserve(50, c.Variant)}
	var err error
	a.Baseline, err = fixturesPCAP(a.BaselineFrames)
	if err == nil {
		a.Input, err = fixturesPCAP(a.CandidateFrames)
	}
	return a, err
}
