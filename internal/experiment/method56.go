package experiment

import "github.com/google/gopacket/layers"

func init() { registerAdvanced(56, method56) }

// method56 owns client SYN-data scheduling. It does not reuse method14's
// simultaneous-open/server SYN hypothesis or infer TFO from payload alone.
func method56(c Config) (advancedArtifacts, error) {
	c = defaults(c)
	if err := validateTCPResearch(c); err != nil {
		return advancedArtifacts{}, err
	}
	base := tcpControlSpecs(c)
	specs := tcpControlSpecs(c)
	cfg := tcpResearchConfig(c)
	if c.Variant != 0 && c.Variant != 2 {
		specs[0].Payload = append([]byte(nil), []byte(c.Payload)...)
		end := c.Seq + uint32(len(c.Payload))
		specs[1].Ack = end
		specs[2].Seq = end
		specs = specs[:3]
	}
	cookieState := cfg.CookieState
	switch c.Variant {
	case 3:
		cookieState = "request"
	case 4:
		cookieState = "present-unverified"
	}
	if cookieState == "request" {
		specs[0].Options = []layers.TCPOption{{OptionType: 34, OptionLength: 2}}
	}
	if cookieState == "present-unverified" {
		specs[0].Options = []layers.TCPOption{{OptionType: 34, OptionLength: 6, OptionData: []byte{1, 2, 3, 4}}}
	}
	switch c.Variant {
	case 5:
		specs[0].Options = []layers.TCPOption{{OptionType: 34, OptionLength: 3, OptionData: []byte{1}}}
	case 6, 7:
		specs = append([]Spec{specs[0], specs[0]}, specs[1:]...)
	case 8:
		specs[1].Flags = "RA"
		specs = specs[:2]
	case 9:
		specs = specs[:1]
	case 10:
		specs[1].Ack += 100000
	case 11:
		// Peer acknowledges SYN alone; original bytes are retransmitted after the
		// handshake. This differs from accepting SYN data during establishment.
		specs[1].Ack = c.Seq
		specs[2].Seq = c.Seq
		specs = append(specs, common(c))
	}
	if cfg.IPVersion == 6 {
		for i := range base {
			base[i].IPv6 = true
		}
		for i := range specs {
			specs[i].IPv6 = true
		}
	}
	a, err := tcpResearchArtifact(c, "TCP-SYN-DATA", base, specs)
	if err != nil {
		return a, err
	}
	if c.Variant == 12 {
		f := &a.CandidateFrames[0]
		f.Bytes = f.Bytes[:min(len(f.Bytes), 44)]
		f.Info.CaptureLength = len(f.Bytes)
	}
	return a, nil
}
