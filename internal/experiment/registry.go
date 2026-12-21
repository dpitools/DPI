package experiment

import (
	"bytes"
	"embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed registry.json advanced_registry.json research_evidence.json
var source embed.FS

type ResearchReference struct {
	ID, Title, URL, Kind, Environment, Country, Date, PublicationDate, MeasurementDate, ExperimentDate, Limitations string
	Authors                                                                                                         []string
}
type Method struct {
	LiveStatus, Implementation                                                             string
	ID                                                                                     int
	Name, Description, Prerequisites, Role, Status, Evidence                               string
	Source                                                                                 []string
	Type, Category, Protocol, EvidenceLevel, Privileges, Environment, EndpointRequirements string
	Dependencies, Ownership, Platforms, TestModes, Limitations, EvidenceIDs                []string
	References                                                                             []ResearchReference
	StableID, ImplementationStatus, ValidationStatus, ExecutionHandler                     string
	Variants                                                                               []string
	ResearchVariantResults                                                                 []ResearchVariantResult
}
type ResearchVariantResult struct {
	Name, SourceID string
	CountryResults map[string]string
	Limitations    string
}

const MethodCount = 57

var catalogueOnce sync.Once
var catalogue []Method

// LoadCatalogue validates the layered registry before any entry is exposed.
// Both API routes and execution resolve methods through this single catalogue.
func LoadCatalogue(parts ...[]byte) ([]Method, error) {
	out := []Method{}
	seen := map[int]bool{}
	for _, part := range parts {
		var entries []Method
		d := json.NewDecoder(bytes.NewReader(part))
		d.DisallowUnknownFields()
		if err := d.Decode(&entries); err != nil {
			return nil, fmt.Errorf("invalid method registry: %w", err)
		}
		if err := d.Decode(new(any)); err != io.EOF {
			return nil, fmt.Errorf("trailing data in method registry")
		}
		for _, m := range entries {
			if m.ID < 1 || m.ID > MethodCount || seen[m.ID] {
				return nil, fmt.Errorf("duplicate or invalid method ID %d", m.ID)
			}
			if m.Name == "" || m.Description == "" || len(m.Source) == 0 {
				return nil, fmt.Errorf("incomplete method %d", m.ID)
			}
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	for id := 1; id <= MethodCount; id++ {
		if !seen[id] {
			return nil, fmt.Errorf("missing method %d", id)
		}
	}
	for i := range out {
		m := &out[i]
		if m.ID <= 23 {
			m.Type = "PACKET_FIXTURE_VALIDATION"
			m.Category = "Original workbook"
			m.Protocol = "TCP"
			if m.ID == 7 {
				m.Protocol = "TLS"
			}
			if m.ID == 12 {
				m.Type = "ADAPTIVE_STRATEGY_FRAMEWORK"
			}
			m.Dependencies = []string{"PacketEngine", "TcpEngine", "DpiEmulator", "ExperimentManager"}
			m.Ownership = []string{"OfflineAnalyzer", "DpiEmulator"}
			if m.Role == "server" {
				m.Type = "SERVER_RESPONSE_PATH_EXPERIMENT"
				m.Ownership = append(m.Ownership, "ServerAgent", "MiddleboxAgent")
			}
			if m.ID >= 8 && m.ID <= 11 {
				m.Type = "TCP_STATE_MACHINE_SIMULATION"
			}
			if m.ID == 7 {
				m.Type = "TLS_FRAMING_EXPERIMENT"
			}
			m.Platforms = []string{"windows", "linux"}
			m.TestModes = []string{"simulation"}
			m.EvidenceLevel = "HYPOTHESIS"
			m.Limitations = []string{"Offline model only; actual endpoint acceptance and current field effectiveness have not been established."}
			m.Environment = "Offline artifact / simulated model"
		}
		m.StableID = fmt.Sprintf("method-%02d", m.ID)
		m.ExecutionHandler = fmt.Sprintf("method%02d.go", m.ID)
		if m.ID <= 23 {
			m.ImplementationStatus = "SIMULATOR_IMPLEMENTED"
			m.ValidationStatus = "SIMULATOR_TESTED"
		}
		if m.ID >= 24 && m.ID != 42 {
			m.TestModes = []string{"offline"}
			if (m.ID >= 51 && m.ID <= 57) || (m.ID >= 24 && m.ID <= 30) || (m.ID >= 37 && m.ID <= 40) || m.ID == 43 || m.ID == 44 {
				m.TestModes = append(m.TestModes, "local-endpoint")
			}
			m.ImplementationStatus = "OFFLINE_IMPLEMENTED"
			m.ValidationStatus = "PARSER_TESTED"
		}
		if m.ID == 42 {
			m.TestModes = []string{"local-endpoint"}
			m.ImplementationStatus = "LAB_IMPLEMENTED"
			m.ValidationStatus = "ENDPOINT_VALIDATED"
			m.ExecutionHandler = "method42.go / quicengine.RunMigration / quic-go Path.Probe and Path.Switch"
		}
		// Report live execution from the adapters that actually exist. The native
		// method mode remains unchanged: an offline or simulated method must not
		// become selectable as a live run merely because it has a packet fixture.
		switch {
		case m.ID == 1 && !rawTCPMethod(m.ID):
			// Method 1 has a separate, fixed-address lab agent. It is not part of
			// the app's ExperimentManager and still needs a privileged lab setup.
			m.LiveStatus = "CONTROLLED_LAB_CLI_ONLY_UNVERIFIED"
		case liveOperation(m.ID) != "":
			m.LiveStatus = "LIVE_CAPTURE_ADAPTER_LAB_UNVERIFIED"
		case slices.Contains(m.TestModes, "local-endpoint"):
			m.LiveStatus = "LOCAL_REPLAY_ONLY"
		case slices.Contains(m.TestModes, "simulation"):
			m.LiveStatus = "SIMULATION_ONLY"
		default:
			m.LiveStatus = "OFFLINE_ONLY"
		}
	}
	return out, nil
}
func Methods() []Method {
	catalogueOnce.Do(func() {
		base, err := source.ReadFile("registry.json")
		if err != nil {
			panic(err)
		}
		advanced, err := source.ReadFile("advanced_registry.json")
		if err != nil {
			panic(err)
		}
		catalogue, err = LoadCatalogue(base, advanced)
		if err != nil {
			panic(err)
		}
	})
	// Return a deep copy: callers cannot mutate the process-wide catalogue.
	b, _ := json.Marshal(catalogue)
	var out []Method
	_ = json.Unmarshal(b, &out)
	return out
}
func MethodByID(id int) (Method, error) {
	for _, m := range Methods() {
		if m.ID == id {
			return m, nil
		}
	}
	return Method{}, fmt.Errorf("unknown method %d", id)
}

func MethodByKey(key string) (Method, error) {
	id, err := strconv.Atoi(strings.TrimPrefix(key, "method-"))
	if err != nil {
		return Method{}, fmt.Errorf("invalid method identity %q", key)
	}
	if strings.HasPrefix(key, "method-") && key != fmt.Sprintf("method-%02d", id) {
		return Method{}, fmt.Errorf("noncanonical method identity %q", key)
	}
	return MethodByID(id)
}

type Config struct {
	Browser *BrowserConfig `json:",omitempty"`
	Chain   []ChainStep    `json:",omitempty"`
	// Lifecycle is installed by the trusted server, never decoded from a request.
	Lifecycle                                                          LiveLifecycle `json:"-"`
	specified                                                          map[string]bool
	Method                                                             int
	Profile                                                            string
	Trials                                                             int
	Seq, Ack                                                           uint32
	Window                                                             uint16
	Scale                                                              uint8
	TSval                                                              uint32
	Payload                                                            string
	Variant                                                            int
	Execution                                                          string
	Input, InputBase64, Hostname, Transport, ObservationMode, Protocol string
	ParserProfiles                                                     []string
	Padding, SegmentSize, TimeoutMS                                    int
	Confirmed                                                          bool
	LiveInterface, LiveFilter, LiveTarget, NetworkMode                 string
	TCPResearch                                                        *TCPResearchConfig
}
type Spec struct {
	Seq, Ack            uint32
	Flags               string
	Window              uint16
	TTL                 uint8
	Payload             []byte
	Options             []layers.TCPOption
	Server, BadChecksum bool
	BadIPChecksum       bool
	UrgentPointer       uint16
	IPv6                bool
	IPOptions           []layers.IPv4Option
}
type Fixture struct {
	Bytes []byte
	Info  gopacket.CaptureInfo
}
type Builder func(Config) []Spec

var builders = map[int]Builder{}

func registerBuilder(id int, builder Builder) {
	if id < 1 || id > 23 || id == 12 || builder == nil || builders[id] != nil {
		panic(fmt.Sprintf("invalid or duplicate packet implementation %d", id))
	}
	builders[id] = builder
}

func common(c Config) Spec {
	return Spec{Seq: c.Seq, Ack: c.Ack, Flags: "PA", Window: c.Window, TTL: 64, Payload: []byte(c.Payload)}
}
func server(c Config) Spec {
	p := common(c)
	p.Seq = c.Ack - 1
	p.Ack = c.Seq
	p.Flags = "SA"
	p.Server = true
	p.Payload = nil
	return p
}
func defaults(c Config) Config {
	if c.Seq == 0 && !c.specified["seq"] {
		c.Seq = 1001
	}
	if c.Ack == 0 && !c.specified["ack"] {
		c.Ack = 5001
	}
	if c.Window == 0 && !c.specified["window"] {
		c.Window = 16384
	}

	if c.TSval == 0 && !c.specified["tsval"] {
		c.TSval = 100000
	}
	if c.Payload == "" && !c.specified["payload"] {
		c.Payload = "GET /LAB HTTP/1.1\r\nHost: example.test\r\n\r\n"
	}
	if c.Profile == "" {
		c.Profile = "permissive"
	}
	if c.Trials == 0 && !c.specified["trials"] {
		c.Trials = 20
	}
	return c
}
func Build(c Config) ([]Fixture, error) {
	if e := validateConfig(c); e != nil {
		return nil, e
	}
	c = defaults(c)
	fn := builders[c.Method]
	if fn == nil {
		return nil, fmt.Errorf("method %d is a strategy-selection framework, not a packet builder", c.Method)
	}
	return Encode(fn(c))
}
func Baseline(c Config) ([]Fixture, error) {
	if e := validateConfig(c); e != nil {
		return nil, e
	}
	c = defaults(c)
	syn := Spec{Seq: c.Seq - 1, Flags: "S", Window: c.Window, TTL: 64, Options: []layers.TCPOption{{OptionType: layers.TCPOptionKindWindowScale, OptionLength: 3, OptionData: []byte{c.Scale}}}}
	if c.Method == 5 && c.Variant != 5 {
		ts := make([]byte, 8)
		binary.BigEndian.PutUint32(ts, c.TSval)
		syn.Options = append(syn.Options, layers.TCPOption{OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: ts})
	}
	sa := server(c)
	sa.Options = syn.Options
	ack := common(c)
	ack.Flags = "A"
	ack.Payload = nil
	return Encode([]Spec{syn, sa, ack, common(c)})
}

func (c *Config) UnmarshalJSON(b []byte) error {
	type plain Config
	var v plain
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return e
	}
	*c = Config(v)
	var keys map[string]json.RawMessage
	if e := json.Unmarshal(b, &keys); e != nil {
		return e
	}
	if keys == nil {
		return fmt.Errorf("experiment config must be an object")
	}
	c.specified = map[string]bool{}
	for k := range keys {
		c.specified[strings.ToLower(k)] = true
	}
	return nil
}
func validateConfig(c Config) error {
	if c.Scale > 14 {
		return fmt.Errorf("Window Scale must be at most 14")
	}
	if len(c.Payload) > 60000 {
		return fmt.Errorf("fixture payload exceeds 60000 bytes")
	}
	if c.Variant < 0 || c.Variant > 20 || (c.Method < 47 && c.Variant > 10) {
		return fmt.Errorf("variant is outside the supported range")
	}
	if len(c.Input) > 1024*1024 || len(c.InputBase64) > 1400000 {
		return fmt.Errorf("input exceeds 1 MiB")
	}
	if c.Padding < 0 || c.Padding > 60000 || c.SegmentSize < 0 || c.SegmentSize > 60000 {
		return fmt.Errorf("invalid padding or segmentation bound")
	}
	maxTimeout := 30000
	if c.Browser != nil && c.Browser.Browser == "manual" {
		maxTimeout = 300000
	}
	if c.TimeoutMS < 0 || c.TimeoutMS > maxTimeout {
		return fmt.Errorf("timeout must be at most %d ms", maxTimeout)
	}
	if c.ObservationMode != "" && c.ObservationMode != "CONTROLLED_LAB" && c.ObservationMode != "DIRECT" && c.ObservationMode != "VPN_UNKNOWN" && c.ObservationMode != "VPN_TUN" && c.ObservationMode != "VPN_OUTER" && c.ObservationMode != "VPN_PROXY" && c.ObservationMode != "VPN_SPLIT_TUNNEL" {
		return fmt.Errorf("invalid observation mode")
	}
	return nil
}
