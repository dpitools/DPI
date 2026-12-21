package experiment

import (
	"fmt"
	"medodpi/internal/packet"
	"runtime"
	"strings"
	"time"
)

type Dependency struct {
	ID, Description string
	Available       bool
	Modes           []string
	Reason          string
}
type Compatibility struct {
	Method       int
	Mode         string
	Available    bool
	Dependencies []Dependency
	Missing      []string
	Evidence     string
}
type Artifact struct {
	ID, Name, SHA256, MediaType, Coverage string
	Bytes                                 int64
}
type Stage struct {
	Name, State, Detail string
	At                  time.Time
}
type EndpointObservation struct {
	Implementation, Version, Address, Outcome, Error, RequestSHA256, ResponseSHA256, ExpectedResponseSHA256 string
	ProtocolAccepted, ApplicationSucceeded                                                                  bool
	DurationMS                                                                                              float64
	HandshakeComplete                                                                                       bool
	InputBytes, WireBytes, WriteChunks                                                                      int
	TLS                                                                                                     *packet.TLSReport `json:",omitempty"`
	Method, RequestTarget, Host                                                                             string
	// MethodEvidence contains measurements produced by a method-specific live
	// adapter. It is intentionally separate from parser observations and from
	// any claim about censorship or bypass effectiveness.
	MethodEvidence  any    `json:",omitempty"`
	WireInput       []byte `json:"-"`
	WireResponse    []byte `json:"-"`
	WireInputSHA256 string
}

// LiveExecution is the evidence envelope for a user-triggered live run. A
// capture file and route observation are reported independently from the
// method outcome; neither is a DPI effectiveness claim.
type LiveExecution struct {
	Pipeline                                                 []PipelineStage
	Browser, NetworkPath                                     any
	Status, Interface, Filter, Target, Protocol, NetworkMode string
	CaptureFileID, CaptureFileName, CaptureCoverage          string
	CapturePackets, CaptureBytes                             uint64
	Started, Ended                                           time.Time
	Plan, InputAnalysis, ResultAnalysis                      any
	RouteEvidence                                            any
	ExecutionLog                                             []string
	Errors                                                   []string
	Stages                                                   []Stage
	Captures                                                 []LiveCapture
	Plans                                                    []LiveMethodPlan
	Outcome                                                  LiveOutcome
	PacketsProcessed                                         uint64
	PacketsGenerated, PacketsTransmitted, PacketsReceived    *uint64
	EndpointResponse                                         any
	MissingRequirements                                      []string
}

type PipelineStage struct {
	Name, State, Detail string
	Started, Ended      time.Time
}

type LiveOutcome struct {
	Executed, Transmitted, Received, Validated, ProtocolDesynchronization string
	Detail                                                                string
}

type LiveCapture struct {
	SHA256                                              string
	Phase, FileID, FileName, Address, Transport, Filter string
	Packets, Bytes                                      uint64
	Started, Ended                                      time.Time
	Flows, ProtocolAnalysis, PacketDetails              any
	PacketDetailsTruncated                              bool
	Error                                               string
}

func Dependencies() []Dependency {
	return []Dependency{
		{"NetworkParser", "Bounded offline IP and UDP analysis", true, []string{"offline"}, "No raw endpoint delivery"},
		{"PacketEngine", "Shared gopacket decoder and original capture bytes", true, []string{"offline", "simulation"}, ""},
		{"TcpReassembly", "Shared bounded first/last-arrival reconstruction", true, []string{"offline", "simulation"}, ""},
		{"IdnaNormalizer", "UTS46/IDNA hostname validation using x/net/idna", true, []string{"offline"}, ""},
		{"QuicTransportAdapter", "Pinned quic-go v0.62.0 local migration transport", true, []string{"local-endpoint"}, "External laboratory deployment remains unvalidated"},
		{"MigrationCapableEndpoint", "Disposable loopback QUIC endpoint", true, []string{"local-endpoint"}, ""},
		{"PathValidation", "quic-go authenticated Path.Probe and Path.Switch", true, []string{"local-endpoint"}, ""},
		{"TcpEngine", "Shared flow tracker, sequence arithmetic and reconstruction", true, []string{"offline", "simulation"}, ""},
		{"HttpParser", "Shared HTTP/1.x and h2c analyzers", true, []string{"offline"}, ""},
		{"DnsParser", "Shared bounded UDP/TCP DNS analyzer", true, []string{"offline"}, ""},
		{"TlsParser", "Shared TLS records, handshake reconstruction and ClientHello parser", true, []string{"offline"}, ""},
		{"QuicParser", "QUICv1 Initial authentication and bounded frame/CRYPTO parsing", true, []string{"offline"}, ""},
		{"ParserDifferentialFramework", "Preserved parser results and exact field-path comparisons", true, []string{"offline"}, ""},
		{"ProtocolRecognizer", "Staged offline protocol recognizer", true, []string{"offline"}, ""},
		{"DpiEmulator", "Named offline hypotheses; not a measured censor replica", true, []string{"simulation", "offline"}, ""},
		{"ExperimentManager", "Existing cancellable manager and SQLite result storage", true, []string{"offline", "simulation"}, ""},
		{"MeasurementEngine", "Per-trial durations, hashes and separately measured endpoint results", true, []string{"offline", "local-endpoint"}, ""},
		{"TransportAdapter", "Disposable loopback migration adapter", true, []string{"local-endpoint"}, "External transport endpoints remain unsupported"},
		{"ClientAgent", "Live method execution in a verified isolated laboratory", false, []string{"lab"}, "Live interception/orchestration has not been validated"},
		{"ServerAgent", "Verified server response-path execution", false, []string{"lab"}, "Server response transformations are not implemented"},
		{"MiddleboxAgent", "Verified isolated router/NFQUEUE execution", false, []string{"lab"}, "No validated interception helper"},
	}
}
func CheckCompatibility(id int, mode string) Compatibility {
	out := Compatibility{Method: id, Mode: mode, Dependencies: []Dependency{}, Missing: []string{}, Evidence: "Dependency availability for the selected mode; this is not endpoint or field validation"}
	m, e := MethodByID(id)
	if e != nil {
		out.Missing = append(out.Missing, e.Error())
		return out
	}
	if mode == "" {
		if id <= 23 {
			mode = "simulation"
		} else {
			mode = "offline"
		}
		out.Mode = mode
	}
	switch mode {
	case "offline", "simulation":
		if id == 42 {
			out.Missing = append(out.Missing, "A migration experiment requires a real migration-capable QUIC transport; passive path observations are available separately")
		}
		if id <= 23 && mode != "simulation" {
			out.Missing = append(out.Missing, "Original workbook runs use explicitly labeled simulation mode")
		}
	case "local-endpoint", "live", "live-endpoint":
		if mode == "live" || mode == "live-endpoint" {
			out.Missing = append(out.Missing, LiveRequirements(Config{Method: id})...)
		}
		if !(rawTCPMethod(id) && mode != "local-endpoint") && !((id >= 24 && id <= 34) || id == 41 || id == 45 || id == 46 || (id >= 37 && id <= 40) || (id >= 51 && id <= 57) || id == 42 || id == 43 || id == 44) {
			out.Missing = append(out.Missing, "No verified controlled live endpoint adapter for this entry")
		}
	case "lab":
		out.Missing = append(out.Missing, "Active live method execution requires an implemented and verified isolated laboratory harness")
	default:
		out.Missing = append(out.Missing, "Unknown execution mode")
	}
	known := map[string]Dependency{}
	for _, d := range Dependencies() {
		known[strings.ToLower(d.ID)] = d
	}
	for _, name := range m.Dependencies {
		d, ok := known[strings.ToLower(name)]
		if !ok {
			out.Missing = append(out.Missing, "Unknown dependency: "+name)
			d = Dependency{ID: name, Description: name, Available: false, Reason: "Dependency has not been registered"}
		}
		out.Dependencies = append(out.Dependencies, d)
		// Agents describe full live prerequisites; offline availability is evaluated
		// separately so their absence does not prevent passive parsing.
		if !d.Available && (mode == "lab" || mode == "live" || name == "QuicTransportAdapter" || name == "MigrationCapableEndpoint" || name == "PathValidation" || name == "TransportAdapter") {
			out.Missing = append(out.Missing, d.Reason)
		}
	}
	out.Available = len(out.Missing) == 0
	return out
}
func validateAdvanced(c Config) error {
	if _, e := Validate(c); e != nil {
		return e
	}
	if c.Method < 24 || c.Method > MethodCount {
		return fmt.Errorf("unknown advanced method")
	}
	mode := c.Execution
	if mode == "" || mode == "simulation" {
		mode = "offline"
	}
	check := CheckCompatibility(c.Method, mode)
	if !check.Available {
		return fmt.Errorf("DEPENDENCY_UNAVAILABLE: %s", strings.Join(check.Missing, "; "))
	}
	if (mode == "local-endpoint" || mode == "live" || mode == "live-endpoint") && ((c.Method >= 37 && c.Method <= 40) || (c.Method >= 51 && c.Method <= 53)) {
		if c.Input != "" || c.InputBase64 != "" {
			return fmt.Errorf("local TLS endpoint mode generates an authenticated handshake; analyze custom bytes in offline mode")
		}
		if c.Hostname != "" && c.Hostname != "example.test" {
			return fmt.Errorf("local TLS endpoint certificate is restricted to example.test")
		}
	}
	if (mode == "local-endpoint" || mode == "live" || mode == "live-endpoint") && !c.Confirmed {
		return fmt.Errorf("explicit confirmation is required for disposable loopback endpoint tests")
	}
	if c.Transport != "" && c.Transport != "udp" && c.Transport != "tcp" {
		return fmt.Errorf("transport must be udp or tcp")
	}
	return nil
}
func PlatformDescription() string { return runtime.GOOS + "/" + runtime.GOARCH }
