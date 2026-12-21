package experiment

import (
	"encoding/hex"
	"fmt"
	"github.com/google/gopacket"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/tcpanalysis"
	"medodpi/internal/tcp"
	"runtime"
	"strings"
)

// TCPResearchConfig contains explicit assumptions, never measured kernel state.
// JSON decoding remains strict through Config's decoder (including this object).
type TCPResearchConfig struct {
	UrgentPointer        *uint16
	ApplicationMode      string
	CookieState          string
	ClientMSS, ServerMSS *uint16
	IPVersion            int
	PathMTU              int
	CaptureOffload       string
}

func tcpResearchConfig(c Config) TCPResearchConfig {
	if c.TCPResearch == nil {
		return TCPResearchConfig{}
	}
	return *c.TCPResearch
}
func validateTCPResearch(c Config) error {
	if c.TCPResearch != nil && c.Method < 55 {
		return fmt.Errorf("TCPResearch configuration is only for Methods 55–57")
	}
	if c.Method < 55 || c.Method > 57 {
		return nil
	}
	v := tcpResearchConfig(c)
	if c.Transport != "" && c.Transport != "tcp" {
		return fmt.Errorf("Methods 55–57 require TCP")
	}
	if c.Execution != "" && c.Execution != "offline" && c.Execution != "simulation" && c.Execution != "local-endpoint" && c.Execution != "live-endpoint" && c.Execution != "live" {
		return fmt.Errorf("UNSUPPORTED: unknown execution mode for method %d", c.Method)
	}
	if c.Payload == "" && c.specified["payload"] {
		return fmt.Errorf("a nonempty control payload is required")
	}
	if v.IPVersion != 0 && v.IPVersion != 4 && v.IPVersion != 6 {
		return fmt.Errorf("IPVersion must be 4 or 6")
	}
	if v.PathMTU != 0 && (v.PathMTU < 68 || v.PathMTU > 65535) {
		return fmt.Errorf("PathMTU assumption must be 68 through 65535, or 0 for unknown")
	}
	if v.CaptureOffload != "" && v.CaptureOffload != "unknown" && v.CaptureOffload != "disabled" && v.CaptureOffload != "possible" {
		return fmt.Errorf("unknown CaptureOffload assumption")
	}
	switch c.Method {
	case 55:
		if v.ApplicationMode != "" && v.ApplicationMode != "inline-hypothesis" && v.ApplicationMode != "oob-hypothesis" {
			return fmt.Errorf("ApplicationMode must be inline-hypothesis or oob-hypothesis")
		}
		if v.ClientMSS != nil || v.ServerMSS != nil || v.PathMTU != 0 || v.CookieState != "" {
			return fmt.Errorf("MSS/MTU/TFO fields do not configure urgent method 55")
		}
	case 56:
		if v.CookieState != "" && v.CookieState != "absent" && v.CookieState != "request" && v.CookieState != "present-unverified" {
			return fmt.Errorf("CookieState must be absent, request or present-unverified; validity requires endpoint evidence")
		}
		if v.UrgentPointer != nil || v.ApplicationMode != "" || v.ClientMSS != nil || v.ServerMSS != nil || v.PathMTU != 0 {
			return fmt.Errorf("unrelated urgent/MSS configuration for method 56")
		}
	case 57:
		if (v.ClientMSS != nil && *v.ClientMSS == 0) || (v.ServerMSS != nil && *v.ServerMSS == 0) {
			return fmt.Errorf("configured MSS must be nonzero; invalid wire options are separate variants")
		}
		if v.UrgentPointer != nil || v.ApplicationMode != "" || v.CookieState != "" {
			return fmt.Errorf("unrelated urgent/TFO configuration for method 57")
		}
	}
	return nil
}

type TCPStreamObservation struct {
	Flow   string
	Stream flow.Stream
	Bytes  []byte
}
type UrgentObservation struct {
	Packet                                    uint64
	Flow, Direction                           string
	Sequence                                  uint32
	URG                                       bool
	Pointer                                   uint16
	Mark                                      *uint32
	Position, Update, State                   string
	InlineProjection, SeparateOctetProjection []byte
}
type TCPResearchEndpoint struct {
	Status, OS, Kernel, Implementation, TCPBehavior, ApplicationDelivery string
}
type SYNObservation struct {
	Packet                             uint64
	Flow, Source, Flags                string
	Sequence, PayloadStart, PayloadEnd uint32
	PayloadBytes, ObserverPayloadBytes int
	FastOpen                           *packet.FastOpenOption
	SemanticClass, ApplicationDelivery string
}
type HandshakeObservation struct {
	Flow, State                             string
	Completed, Rejected                     bool
	SYNDataBytes                            uint32
	AcknowledgedSYNData                     uint32
	ApplicationDelivery, EndpointAcceptance string
}
type MSSAdvertisement struct {
	Packet         uint64
	Flow, Endpoint string
	IPVersion      int
	Value          *uint16
	DefaultSendMSS int
	Valid          bool
}
type MSSSegmentObservation struct {
	Packet                                                                                    uint64
	Flow, Sender, Receiver                                                                    string
	IPVersion, IPHeaderBytes, TCPHeaderBytes, IPPacketBytes, CapturedFrameBytes, PayloadBytes int
	PeerAdvertisedMSS                                                                         *uint16
	PeerHandshakeObserved, DefaultUsed                                                        bool
	PeerSendUpperBound, EffectiveSendMSS                                                      *int
	PathMTUAssumption                                                                         int
	Relation, OffloadAssessment                                                               string
}

func unsupportedTCPEndpoint() TCPResearchEndpoint {
	return TCPResearchEndpoint{Status: "UNSUPPORTED", OS: runtime.GOOS, Kernel: "NOT_MEASURED", Implementation: "No verified raw TCP / urgent socket / peer-segmentation endpoint adapter", TCPBehavior: "NOT_MEASURED", ApplicationDelivery: "NOT_MEASURED"}
}

func researchStreams(v tcpanalysis.Report) ([]TCPStreamObservation, bool) {
	out := []TCPStreamObservation{}
	complete := true
	for _, f := range v.Flows {
		for _, s := range f.Stream("first") {
			if s.Bytes == 0 && s.Gaps == 0 && !s.Truncated {
				continue
			}
			raw, _ := hex.DecodeString(strings.ReplaceAll(s.Hex, " ", ""))
			if s.Gaps > 0 || s.Truncated {
				complete = false
				raw = nil
			}
			out = append(out, TCPStreamObservation{Flow: f.ID, Stream: s, Bytes: raw})
		}
	}
	return out, complete
}

func analyzeTCPResearch(input []byte, protocol, profile string) differential.Result {
	r := differential.NewResult(protocol, profile, "MedoDPI shared packet/TCP observer", len(input))
	v, err := tcpanalysis.AnalyzePCAP(input)
	if err != nil {
		r.Error(0, err.Error())
		return r
	}
	streams, complete := researchStreams(v)
	for _, p := range v.Packets {
		if p.Truncated || p.DecodeError {
			r.Error(int(p.Number), "truncated or malformed captured TCP packet")
		}
		for _, e := range p.OptionErrors {
			r.Error(int(p.Number), e)
		}
	}
	r.Fields = map[string]any{"RawTCPObservations": v.Packets, "TCPState": v, "ReconstructedStreams": streams, "Endpoint": unsupportedTCPEndpoint()}
	if len(v.Packets) == 0 {
		r.Error(0, "no TCP packet observations")
	}
	switch protocol {
	case "TCP-URG":
		if profile != "rfc9293" && profile != "legacy-last-octet-hypothesis" {
			r.Error(0, "unknown urgent pointer profile")
			return r
		}
		observations, ok := urgentObservations(v, streams, profile)
		complete = complete && ok
		if len(v.Flows) == 0 {
			complete = false
		}
		for _, f := range v.Flows {
			if !f.Handshake {
				complete = false
			}
		}
		r.Fields["UrgentIndications"] = observations
		r.Normalized = map[string]any{"UrgentIndications": observations, "Streams": streams}
		r.Warnings = append(r.Warnings, "Application projections are hypotheses only; TCP urgent indication is not an independent out-of-band byte stream")
	case "TCP-SYN-DATA":
		if profile != "rfc9293" && profile != "syn-header-only-hypothesis" {
			r.Error(0, "unknown SYN-data profile")
			return r
		}
		syns, handshakes, ok := synDataObservations(v, profile)
		complete = complete && ok
		r.Fields["SYNData"] = syns
		r.Fields["Handshakes"] = handshakes
		r.Normalized = map[string]any{"SYNData": syns, "Handshakes": handshakes, "Streams": streams}
		r.Warnings = append(r.Warnings, "SYN payload and acknowledged sequence space do not establish application delivery or Fast Open cookie validity")
	case "TCP-MSS":
		if profile != "rfc9293" && profile != "fixed-header-hypothesis" {
			r.Error(0, "unknown MSS profile")
			return r
		}
		ads, segments, ok := mssObservations(v, profile, 0, "unknown")
		complete = complete && ok
		r.Fields["Advertisements"] = ads
		r.Fields["ObservedSegmentation"] = segments
		r.Normalized = map[string]any{"Advertisements": ads, "ObservedSegmentation": segments}
		r.Warnings = append(r.Warnings, "MSS is directional maximum payload guidance, not an exact segment size; path MTU and capture offloads require independent evidence")
	default:
		r.Error(0, "unsupported TCP research family")
	}
	r.Finish(len(input), len(input))
	r.Complete = r.Complete && complete
	return r
}

func mssObservations(v tcpanalysis.Report, profile string, mtu int, offload string) ([]MSSAdvertisement, []MSSSegmentObservation, bool) {
	ads := []MSSAdvertisement{}
	segments := []MSSSegmentObservation{}
	complete := len(v.Flows) > 0
	type advertisement struct {
		value *uint16
		valid bool
	}
	known := map[string]advertisement{}
	for _, p := range v.Packets {
		if !strings.Contains(p.Flags, "S") {
			continue
		}
		endpoint := fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort)
		key := p.FlowID + "/" + endpoint
		valid := !p.Truncated && !p.DecodeError && len(p.OptionErrors) == 0
		known[key] = advertisement{p.MSS, valid}
		def := 536
		if p.IPVersion == 6 {
			def = 1220
		}
		ads = append(ads, MSSAdvertisement{Packet: p.Number, Flow: p.FlowID, Endpoint: endpoint, IPVersion: p.IPVersion, Value: p.MSS, DefaultSendMSS: def, Valid: valid})
	}
	for _, p := range v.Packets {
		if p.Transport != "TCP" || p.PayloadLength == 0 {
			continue
		}
		sender := fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort)
		receiver := fmt.Sprintf("[%s]:%d", p.Destination, p.DstPort)
		o := MSSSegmentObservation{Packet: p.Number, Flow: p.FlowID, Sender: sender, Receiver: receiver, IPVersion: p.IPVersion, IPHeaderBytes: p.IPHeaderLength, TCPHeaderBytes: p.HeaderLength, IPPacketBytes: p.IPLength, CapturedFrameBytes: p.CaptureLength, PayloadBytes: p.PayloadLength, PathMTUAssumption: mtu, Relation: "INCONCLUSIVE_NEGOTIATION_NOT_CAPTURED", OffloadAssessment: "UNKNOWN"}
		if offload == "possible" {
			o.OffloadAssessment = "POSSIBLE_GSO_GRO_TSO_LRO_AGGREGATION"
		}
		if offload == "disabled" {
			o.OffloadAssessment = "USER_ASSUMPTION_DISABLED_NOT_INDEPENDENTLY_VERIFIED"
		}
		peer, seen := known[p.FlowID+"/"+receiver]
		o.PeerHandshakeObserved = seen
		if seen && peer.valid {
			mss := 536
			if p.IPVersion == 6 {
				mss = 1220
			}
			o.DefaultUsed = peer.value == nil
			o.PeerAdvertisedMSS = peer.value
			if peer.value != nil {
				mss = int(*peer.value)
			}
			fixedIP := 20
			if p.IPVersion == 6 {
				fixedIP = 40
			}
			extraIP := max(0, p.IPHeaderLength-fixedIP)
			tcpHeader := p.HeaderLength
			if profile == "fixed-header-hypothesis" {
				extraIP = 0
				tcpHeader = 20
			}
			limit := max(0, mss+20-tcpHeader-extraIP)
			o.PeerSendUpperBound = &limit
			if mtu > 0 {
				effective := max(0, min(mss+20, mtu-fixedIP)-tcpHeader-extraIP)
				o.EffectiveSendMSS = &effective
				limit = effective
			}
			o.Relation = "SMALLER_THAN_MODEL_LIMIT"
			if p.PayloadLength == limit {
				o.Relation = "AT_MODEL_LIMIT"
			}
			if p.PayloadLength > limit {
				o.Relation = "EXCEEDS_MODEL_LIMIT_CAPTURE_OFFLOAD_OR_ASSUMPTIONS_UNRESOLVED"
				if offload == "possible" {
					o.Relation = "INCONCLUSIVE_OFFLOAD_CANDIDATE"
				}
			}
		} else {
			complete = false
		}
		if p.Truncated || p.DecodeError {
			complete = false
		}
		segments = append(segments, o)
	}
	return ads, segments, complete
}

func synDataObservations(v tcpanalysis.Report, profile string) ([]SYNObservation, []HandshakeObservation, bool) {
	out := []SYNObservation{}
	hs := []HandshakeObservation{}
	complete := len(v.Flows) > 0
	for _, p := range v.Packets {
		if !strings.Contains(p.Flags, "S") {
			continue
		}
		start := p.Seq + 1
		o := SYNObservation{Packet: p.Number, Flow: p.FlowID, Source: p.Source, Flags: p.Flags, Sequence: p.Seq, PayloadStart: start, PayloadEnd: start + uint32(p.PayloadLength), PayloadBytes: p.PayloadLength, ObserverPayloadBytes: p.PayloadLength, FastOpen: p.TFO, SemanticClass: "ORDINARY_SYN", ApplicationDelivery: "NOT_MEASURED"}
		if p.PayloadLength > 0 {
			o.SemanticClass = "TRADITIONAL_SYN_DATA_BUFFERING_REQUIRED_UNTIL_ESTABLISHED"
		}
		if p.TFO != nil {
			o.SemanticClass = "TFO_OPTION_PRESENT_EARLY_DELIVERY_AND_COOKIE_VALIDITY_UNVERIFIED"
		}
		if profile == "syn-header-only-hypothesis" {
			o.ObserverPayloadBytes = 0
		}
		out = append(out, o)
	}
	for _, f := range v.Flows {
		h := HandshakeObservation{Flow: f.ID, State: f.State, Completed: f.Handshake, Rejected: f.Resets > 0, SYNDataBytes: f.Directions[0].SYNDataBytes, ApplicationDelivery: "NOT_MEASURED", EndpointAcceptance: "NOT_MEASURED"}
		if f.SYNACKSeen && f.Directions[0].Initial != nil {
			h.AcknowledgedSYNData = f.SYNACKAcknowledgement - (*f.Directions[0].Initial + 1)
		}
		if !h.Completed || h.Rejected {
			complete = false
		}
		hs = append(hs, h)
	}
	return out, hs, complete
}

func urgentObservations(v tcpanalysis.Report, streams []TCPStreamObservation, profile string) ([]UrgentObservation, bool) {
	out := []UrgentObservation{}
	complete := true
	marks := map[string]uint32{}
	for _, p := range v.Packets {
		if p.Transport != "TCP" {
			continue
		}
		o := UrgentObservation{Packet: p.Number, Flow: p.FlowID, Direction: fmt.Sprintf("%s:%d", p.Source, p.SrcPort), Sequence: p.Seq, URG: strings.Contains(p.Flags, "U"), Pointer: p.UrgentPointer, Position: "IGNORED_WITHOUT_URG", State: "OBSERVATION_ONLY"}
		if !o.URG {
			out = append(out, o)
			continue
		}
		mark := p.Seq + uint32(p.UrgentPointer)
		if profile == "legacy-last-octet-hypothesis" {
			mark++
		}
		o.Mark = &mark
		o.Position = "BEYOND_CAPTURED_STREAM"
		o.Update = "INITIAL_INDICATION"
		key := p.FlowID + "/" + o.Direction
		if prev, ok := marks[key]; ok {
			if tcp.After(mark, prev) {
				o.Update = "ADVANCING"
			} else if mark == prev {
				o.Update = "REPEATED"
			} else {
				o.Update = "RECEDING_OR_REORDERED"
			}
		}
		marks[key] = mark
		if p.UrgentPointer == 0 {
			o.State = "ZERO_OFFSET_NO_FORWARD_MARK"
			complete = false
		}
		found := false
		for _, s := range streams {
			if s.Flow != p.FlowID || s.Stream.Endpoint != fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort) {
				continue
			}
			o.InlineProjection = append([]byte(nil), s.Bytes...)
			at := int64(int32(mark - s.Stream.SequenceBase))
			if at > 0 && at <= int64(len(s.Bytes)) && s.Stream.Gaps == 0 && !s.Stream.Truncated {
				found = true
				o.Position = "WITHIN_RECONSTRUCTED_STREAM"
				o.State = "PARSER_MARK_OBSERVED"
				o.SeparateOctetProjection = append(append([]byte(nil), s.Bytes[:at-1]...), s.Bytes[at:]...)
			}
		}
		if !found {
			complete = false
		}
		out = append(out, o)
	}
	return out, complete
}

func tcpResearchArtifact(c Config, protocol string, baseline, candidate []Spec) (advancedArtifacts, error) {
	a := advancedArtifacts{Protocol: protocol}
	var err error
	a.BaselineFrames, err = Encode(baseline)
	if err != nil {
		return a, err
	}
	a.CandidateFrames, err = Encode(candidate)
	if err != nil {
		return a, err
	}
	a.Observe = func(r differential.Report) any {
		frames := []Fixture{}
		if len(r.Results) > 0 {
			if v, ok := r.Results[0].Fields["TCPState"].(tcpanalysis.Report); ok {
				for _, p := range v.Packets {
					frames = append(frames, Fixture{Bytes: p.Raw, Info: gopacket.CaptureInfo{Timestamp: p.Timestamp, CaptureLength: p.CaptureLength, Length: p.Length}})
				}
			}
		}
		return map[string]any{"StableID": fmt.Sprintf("method-%02d", c.Method), "SubtestID": fmt.Sprintf("method-%02d/variant-%02d", c.Method, c.Variant), "Configuration": c, "ParserResults": r.Results, "Emulator": Simulate(frames, "strict"), "Endpoint": unsupportedTCPEndpoint(), "Evidence": "Offline byte and state observations; no kernel or application delivery inferred"}
	}
	return a, nil
}

func tcpControlSpecs(c Config) []Spec {
	c = defaults(c)
	return []Spec{{Seq: c.Seq - 1, Flags: "S", TTL: 64, Window: c.Window}, {Seq: c.Ack - 1, Ack: c.Seq, Flags: "SA", TTL: 64, Window: c.Window, Server: true}, {Seq: c.Seq, Ack: c.Ack, Flags: "A", TTL: 64, Window: c.Window}, common(c)}
}
