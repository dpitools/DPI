package experiment

import "medodpi/internal/protocol/differential"

func init() { registerAdvanced(47, method47) }

// method47 constructs sequence-identified segments, preserving arrival order
// separately; the shared tracker supplies gaps, overlaps and both byte policies.
func method47(c Config) (advancedArtifacts, error) {
	payload := []byte(defaults(c).Payload)
	split := c.SegmentSize
	if split == 0 {
		split = 7
	}
	if c.Variant == 0 {
		split = len(payload)
	}
	a, err := streamArtifact(c, payload, split, false)
	if err != nil {
		return a, err
	}
	if c.Variant == 8 { // distinct simultaneous flow, not a second stream on one tuple
		other := defaults(c)
		other.Seq += 100
		frames, e := tcpFrames(other, []byte("SECOND_FLOW"), 3)
		if e != nil {
			return a, e
		}
		// Encode shared TCP frames using a distinct source port, repairing checksums.
		for i, f := range frames {
			p := decodeTCPFixture(f)
			p.SrcPort += 1
			p.DstPort += 1
			frames[i], e = encodeTCPPacket(f, p)
			if e != nil {
				return a, e
			}
		}
		a.CandidateFrames = append(a.CandidateFrames, frames...)
		a.Input, err = fixturesPCAP(a.CandidateFrames)
	}
	a.Observe = func(r differential.Report) any {
		return map[string]any{"SpecimenID": c.Variant, "PacketParserAndTCP": r.Results, "EmulatorFirstArrival": Simulate(a.CandidateFrames, "permissive"), "EmulatorLastArrival": Simulate(a.CandidateFrames, "last-arrival"), "Provenance": "All packet bytes are synthetic fixtures; decoy/control labels do not establish endpoint receipt", "Endpoint": "NOT_MEASURED"}
	}
	return a, err
}
