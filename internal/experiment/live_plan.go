package experiment

import (
	"fmt"
	"medodpi/internal/flow"
	"net"
	"strconv"
)

// LiveMethodPlan is generated from the authoritative method catalogue before
// a live run. It is data, not a success claim: the independent validator and
// the adapter must both complete before the run is classified as executed.
type LiveMethodPlan struct {
	Variant                                                    int
	VariantName, Operation, Target, CandidateTarget, Transport string
	PacketLimit, TimeoutMS                                     int
	BaselinePackets                                            uint64
	BaselineAccepted                                           bool
	InitialConnectionState                                     []*flow.Flow
	Parameters                                                 map[string]any
	Validated                                                  bool
	MethodID                                                   int
	MethodName                                                 string
	Protocol                                                   string
	ExecutionLocation                                          string
	RequiredCapabilities                                       []string
	RequiredPermissions                                        []string
	RequiresServerAgent                                        bool
	RequiresProtocolAgent                                      bool
	CaptureRequirements                                        []string
	ExpectedObservations                                       []string
	ValidationRules                                            []string
	EvidenceBoundary                                           string
}

func BuildLivePlan(c Config) (LiveMethodPlan, error) {
	m, err := MethodByID(c.Method)
	if err != nil {
		return LiveMethodPlan{}, err
	}
	plan := LiveMethodPlan{
		Variant:     c.Variant,
		PacketLimit: 12000, TimeoutMS: c.TimeoutMS,
		Parameters:            map[string]any{"SegmentSize": c.SegmentSize, "Padding": c.Padding},
		MethodID:              m.ID,
		MethodName:            m.Name,
		Protocol:              m.Protocol,
		ExecutionLocation:     m.Role,
		RequiredCapabilities:  append([]string(nil), m.Dependencies...),
		RequiredPermissions:   []string{"explicitly authorized controlled endpoint"},
		RequiresServerAgent:   m.Role == "server",
		RequiresProtocolAgent: m.Protocol == "TLS" || m.Protocol == "QUIC" || m.Protocol == "DNS",
		CaptureRequirements: []string{
			"selected interface",
			"method flow five-tuple",
			"timestamps and original packet bytes",
		},
		ExpectedObservations: []string{
			"packets transmitted by the adapter",
			"packets received by the controlled endpoint",
			"endpoint response and connection state",
		},
		ValidationRules: []string{
			"validate method prerequisites before transmission",
			"separate transmitted, received and application-validated outcomes",
		},
		EvidenceBoundary: "Controlled endpoint evidence only; no public-network DPI effectiveness is inferred.",
	}
	if plan.TimeoutMS == 0 {
		plan.TimeoutMS = 30000
	}
	if c.Variant >= 0 && c.Variant < len(m.Variants) {
		plan.VariantName = m.Variants[c.Variant]
	}
	plan.Operation = liveOperation(c.Method)
	if plan.Operation != "" {
		plan.ExecutionLocation = "application-owned loopback client and server"
	}
	if c.Method <= 23 {
		plan.ExecutionLocation = "controlled Linux laboratory"
		plan.RequiredPermissions = append(plan.RequiredPermissions, "owned Linux namespace and packet-injection capability")
		plan.CaptureRequirements = append(plan.CaptureRequirements, "client, middlebox and server observation points")
	}
	if c.Method >= 55 && c.Method <= 57 {
		plan.ExecutionLocation = "Linux TCP endpoint adapter"
		plan.RequiredCapabilities = append(plan.RequiredCapabilities, "Linux TCP socket controls")
	}
	if c.Method == 42 {
		plan.RequiresProtocolAgent = true
		plan.ExecutionLocation = "controlled QUIC endpoint"
	}
	if c.Execution != "live" && c.Execution != "live-endpoint" && c.Execution != "local-endpoint" {
		return LiveMethodPlan{}, fmt.Errorf("live plan requires an explicit live execution mode")
	}
	return plan, nil
}

func ValidateLivePlan(plan LiveMethodPlan) error {
	if plan.MethodID < 1 || plan.MethodID > MethodCount || plan.MethodName == "" || plan.Protocol == "" {
		return fmt.Errorf("live plan is incomplete")
	}
	if len(plan.CaptureRequirements) == 0 || len(plan.ValidationRules) == 0 {
		return fmt.Errorf("live plan has no capture or validation requirements")
	}
	method, err := MethodByID(plan.MethodID)
	if err != nil || plan.MethodName != method.Name || plan.Protocol != method.Protocol {
		return fmt.Errorf("plan identity does not match the authoritative method")
	}
	if plan.Operation != liveOperation(plan.MethodID) || plan.Operation == "" {
		return fmt.Errorf("method has no live operation adapter")
	}
	if plan.Variant < 0 || plan.Variant >= len(method.Variants) || plan.VariantName != method.Variants[plan.Variant] {
		return fmt.Errorf("plan variant does not match the selected method")
	}
	if plan.Target == "" || (plan.Transport != "tcp" && plan.Transport != "udp") || plan.PacketLimit < 1 || plan.PacketLimit > 12000 || plan.TimeoutMS < 1 || plan.TimeoutMS > 30000 {
		return fmt.Errorf("plan requires a bounded exact endpoint and transport")
	}
	host, port, parseErr := net.SplitHostPort(plan.Target)
	ip := net.ParseIP(host)
	number, numberErr := strconv.Atoi(port)
	if parseErr != nil || ip == nil || !ip.Equal(net.IPv4(127, 0, 0, 1)) || numberErr != nil || number < 1 || number > 65535 {
		return fmt.Errorf("plan target is not an exact owned loopback endpoint")
	}
	if plan.CandidateTarget != "" {
		candidateHost, candidatePort, candidateErr := net.SplitHostPort(plan.CandidateTarget)
		candidateNumber, nErr := strconv.Atoi(candidatePort)
		if candidateErr != nil || candidateHost != host || nErr != nil || candidateNumber < 1 || candidateNumber > 65535 {
			return fmt.Errorf("candidate must use a valid owned endpoint on the same authorized address")
		}
	}
	if !plan.BaselineAccepted || plan.BaselinePackets == 0 || len(plan.InitialConnectionState) == 0 {
		return fmt.Errorf("real captured baseline and accepted control exchange are required")
	}
	observed := false
	for _, state := range plan.InitialConnectionState {
		if state == nil || state.Server != fmt.Sprintf("[%s]:%s", host, port) {
			continue
		}
		if plan.Transport == "udp" && state.Transport == "UDP" {
			observed = true
		}
		if plan.Transport == "tcp" && state.Transport == "TCP" && state.Handshake && state.Directions[0].Initial != nil && state.Directions[1].Initial != nil {
			observed = true
		}
	}
	if !observed {
		return fmt.Errorf("baseline lacks a matching observed flow and complete TCP handshake when required")
	}
	return nil
}

func liveOperation(id int) string {
	if rawTCPMethod(id) {
		return fmt.Sprintf("method %02d packet operation calculated from the current candidate TCP connection", id)
	}
	operations := map[int]string{
		31: "mutate ACK ordering in an actual authenticated client Initial", 32: "insert CRYPTO ranges into an actual client Initial", 33: "repeat actual ClientHello CRYPTO ranges", 34: "vary SNI inside an actual client Initial", 41: "measure live protocol preface recognition at an instrumented endpoint", 45: "mutate authenticated Initial reserved bits", 46: "fragment actual ClientHello CRYPTO ranges",
		24: "send CL/TE ambiguity to the owned HTTP parser", 25: "send absolute-URI and Host authority variant",
		26: "send HTTP/1.0 authority variant", 27: "send h2c preface and frame variant", 28: "send HTTP delimiter variant",
		29: "send DNS compression-pointer variant", 30: "send DNS header and record-count variant",
		37: "fragment the actual TLS ClientHello write or records", 38: "vary actual ClientHello record versions",
		39: "derive a record boundary from actual ClientHello SNI offsets", 40: "inflate the actual ClientHello using ALPN entries",
		42: "validate and switch an authenticated QUIC connection path",
		43: "send DNS name-placement variant", 44: "send DNS question-count variant",
		51: "insert records around the actual ClientHello", 52: "vary actual TLS record and handshake framing",
		53: "vary actual ClientHello SNI structure", 55: "exercise Linux urgent-data socket controls",
		56: "exercise Linux SYN-data socket controls", 57: "set and observe directional Linux TCP MSS controls",
	}
	return operations[id]
}

// LiveRequirements checks the actual wire adapter, separately from an offline
// builder or a local parser replay. An unsupported variant must not silently
// execute another variant's socket operation.
func LiveRequirements(c Config) []string {
	missing := []string{}
	if rawTCPMethod(c.Method) {
		missing = append(missing, rawTCPRequirements(c)...)
	}
	if c.Method >= 55 && c.TCPResearch != nil {
		v := c.TCPResearch
		if v.UrgentPointer != nil || v.ApplicationMode != "" || v.CookieState != "" || v.IPVersion == 6 || v.PathMTU != 0 || v.CaptureOffload != "" {
			missing = append(missing, "selected TCPResearch assumptions need a dedicated live adapter; socket controls cannot enforce these fixture fields")
		}
	}
	if liveOperation(c.Method) == "" {
		missing = append(missing, "method-specific live wire adapter is not implemented")
		if m, err := MethodByID(c.Method); err == nil && m.Role == "server" {
			missing = append(missing, "controlled server response-path agent and interception/verdict adapter")
		}
		if c.Method == 54 {
			missing = append(missing, "TCP segmentation adapter; reconstructed HTTP replay does not execute segment reordering or overlap")
		}
	}
	if c.Method == 38 && c.Variant > 2 {
		missing = append(missing, "TLS handshake transcript-aware version adapter for this variant")
	}
	if c.Method == 55 && c.Variant != 0 && c.Variant != 2 {
		missing = append(missing, "urgent-pointer wire adapter for the selected variant")
	}
	if c.Method == 56 && c.Variant != 0 && c.Variant != 2 && c.Variant != 3 {
		missing = append(missing, "SYN-data wire adapter for the selected variant")
	}
	if c.Method == 57 && c.Variant != 0 && c.Variant != 4 && c.Variant != 5 {
		missing = append(missing, "MSS wire adapter for the selected variant")
	}
	return missing
}
