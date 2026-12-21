package experiment

import "medodpi/internal/protocol/differential"

func init() { registerAdvanced(55, method55) }

// method55 retains the entire normal stream. Urgent marks and application
// projections are separate observations; neither substitutes for OS socket I/O.
func method55(c Config) (advancedArtifacts, error) {
	c = defaults(c)
	if err := validateTCPResearch(c); err != nil {
		return advancedArtifacts{}, err
	}
	base := tcpControlSpecs(c)
	specs := append([]Spec(nil), base...)
	p := &specs[3]
	p.UrgentPointer = 4
	if c.Variant == 0 {
		p.UrgentPointer = 0
	}
	if c.Variant != 0 && c.Variant != 1 {
		p.Flags += "U"
	}
	switch c.Variant {
	case 3:
		p.UrgentPointer = 1
	case 4:
		p.UrgentPointer = uint16(len(p.Payload))
	case 5, 6, 13:
		body := append([]byte(nil), p.Payload...)
		split := max(1, len(body)/2)
		p.Payload = body[:split]
		p.UrgentPointer = uint16(len(body))
		q := *p
		q.Seq += uint32(split)
		q.Payload = body[split:]
		q.Flags = "PA"
		q.UrgentPointer = 0
		specs = append(specs, q)
		if c.Variant == 6 {
			specs[3], specs[4] = specs[4], specs[3]
		}
		if c.Variant == 13 {
			specs = specs[:4]
		}
	case 7:
		specs = append(specs, *p)
	case 8, 9:
		q := *p
		q.Payload = nil
		q.Flags = "AU"
		q.UrgentPointer = 8
		if c.Variant == 9 {
			q.UrgentPointer = 2
		}
		specs = append(specs, q)
	case 10:
		p.UrgentPointer = 0
	case 11:
		p.UrgentPointer = 65535
	}
	cfg := tcpResearchConfig(c)
	if cfg.UrgentPointer != nil {
		for i := range specs {
			if specs[i].UrgentPointer != 0 || i == 3 {
				specs[i].UrgentPointer = *cfg.UrgentPointer
			}
		}
	}
	if cfg.IPVersion == 6 {
		for i := range specs {
			specs[i].IPv6 = true
		}
		for i := range base {
			base[i].IPv6 = true
		}
	}
	a, err := tcpResearchArtifact(c, "TCP-URG", base, specs)
	if err != nil {
		return a, err
	}
	if c.Variant == 12 {
		i := len(a.CandidateFrames) - 1
		f := &a.CandidateFrames[i]
		f.Bytes = f.Bytes[:len(f.Bytes)-8]
		f.Info.CaptureLength = len(f.Bytes)
	}
	mode := cfg.ApplicationMode
	if mode == "" {
		mode = "inline-hypothesis"
	}
	if c.Variant == 15 {
		mode = "oob-hypothesis"
	}
	observe := a.Observe
	a.Observe = func(r differential.Report) any {
		return map[string]any{"ApplicationModeHypothesis": mode, "SharedObservations": observe(r), "ApplicationDelivery": "UNSUPPORTED_NOT_MEASURED"}
	}
	return a, nil
}
