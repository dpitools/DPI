package experiment

import (
	"encoding/json"
	"fmt"
	"strings"
)

func Validate(c Config) (Compatibility, error) {
	if len(c.Chain) > 0 {
		if err := validateChainConfig(c); err != nil {
			return Compatibility{}, err
		}
	}
	if err := validateTCPResearch(c); err != nil {
		return Compatibility{}, err
	}
	if e := validateConfig(c); e != nil {
		return Compatibility{}, e
	}
	c = defaults(c)
	if (c.Method == 48 || c.Method == 50) && c.Protocol != "" && c.Protocol != "ipv4" && c.Protocol != "ipv6" {
		return Compatibility{}, fmt.Errorf("network specimen IP version must be ipv4 or ipv6")
	}
	desc, e := MethodByID(c.Method)
	if e != nil {
		return Compatibility{}, e
	}
	if c.Method == 42 && (c.Input != "" || c.InputBase64 != "" || c.Variant != 0) {
		return Compatibility{}, fmt.Errorf("migration uses controlled application data and variant 0 only")
	}
	if len(desc.Variants) > 0 && c.Variant >= len(desc.Variants) {
		return Compatibility{}, fmt.Errorf("method %d variant must be 0 through %d", c.Method, len(desc.Variants)-1)
	}
	if c.Trials < 1 || c.Trials > 100 {
		return Compatibility{}, fmt.Errorf("trials must be 1 through 100")
	}
	mode := c.Execution
	if mode == "" {
		if c.Method <= 23 {
			mode = "simulation"
		} else {
			mode = "offline"
		}
	}
	if c.Method >= 24 && mode == "simulation" {
		mode = "offline"
	}
	if c.Method <= 23 && !validProfile(c.Profile) {
		return Compatibility{}, fmt.Errorf("unknown emulator profile")
	}
	if c.Input != "" && c.InputBase64 != "" {
		return Compatibility{}, fmt.Errorf("supply text input or base64, not both")
	}
	if (c.Method == 35 || c.Method == 36) && (c.Input != "" || c.InputBase64 != "") {
		return Compatibility{}, fmt.Errorf("use the TCP parser comparison endpoint to analyze an imported PCAP; this experiment generates its own controlled fixtures")
	}
	if c.Method >= 24 {
		protocol := desc.Protocol
		for _, prefix := range []string{"HTTP-STREAM", "HTTP", "QUIC", "TLS", "DNS"} {
			if strings.HasPrefix(protocol, prefix) {
				protocol = prefix
				break
			}
		}
		if c.Method == 41 {
			protocol = "RECOGNITION"
		}
		if e := ValidateProfiles(protocol, c.ParserProfiles); e != nil {
			return Compatibility{}, e
		}
	}
	if c.Transport != "" && c.Transport != "udp" && c.Transport != "tcp" {
		return Compatibility{}, fmt.Errorf("transport must be udp or tcp")
	}
	if (c.Method >= 31 && c.Method <= 34 || c.Method == 45 || c.Method == 46) && c.Transport == "tcp" {
		return Compatibility{}, fmt.Errorf("QUIC requires UDP transport")
	}
	if (mode == "local-endpoint" || mode == "live" || mode == "live-endpoint") && !c.Confirmed {
		return Compatibility{}, fmt.Errorf("explicit confirmation is required for disposable loopback endpoint tests")
	}
	if (mode == "local-endpoint" || mode == "live" || mode == "live-endpoint") && ((c.Method >= 37 && c.Method <= 40) || (c.Method >= 51 && c.Method <= 53)) {
		if c.Input != "" || c.InputBase64 != "" {
			return Compatibility{}, fmt.Errorf("local TLS endpoint mode generates an authenticated handshake; analyze custom bytes in offline mode")
		}
		if c.Hostname != "" && c.Hostname != "example.test" {
			return Compatibility{}, fmt.Errorf("local TLS endpoint certificate is restricted to example.test")
		}
	}
	if c.Browser != nil {
		missing := BrowserMethodRequirements(c)
		if mode != "live" && mode != "live-endpoint" {
			missing = append(missing, "browser testing requires live execution")
		}
		if !c.Confirmed || !c.Browser.Authorized {
			missing = append(missing, "authorize the exact controlled browser endpoint")
		}
		if c.Transport == "udp" && !BrowserQUICMethod(c.Method) {
			missing = append(missing, "browser CONNECT adapter supports TCP only")
		}
		if c.Input != "" || c.InputBase64 != "" {
			missing = append(missing, "browser methods require captured input, not supplied fixtures")
		}
		return Compatibility{Method: c.Method, Mode: "browser-live", Available: len(missing) == 0, Missing: missing, Evidence: "Browser adapter preflight; capture, browser and upstream path still require runtime verification"}, nil
	}
	return CheckCompatibility(c.Method, mode), nil
}
func ValidateProfiles(protocol string, profiles []string) error {
	if len(profiles) > 8 {
		return fmt.Errorf("at most eight parser profiles")
	}
	allowed := map[string][]string{"TCP-URG": {"rfc9293", "legacy-last-octet-hypothesis"}, "TCP-SYN-DATA": {"rfc9293", "syn-header-only-hypothesis"}, "TCP-MSS": {"rfc9293", "fixed-header-hypothesis"}, "HTTP": {"strict", "reference", "experimental-cl", "experimental-te"}, "DNS": {"strict", "reference", "experimental"}, "TLS": {"stream", "strict", "record-local-hypothesis"}, "QUIC": {"strict", "reference", "first-arrival", "last-arrival"}, "TCP": {"shared-observer", "first-arrival", "last-arrival"}, "HTTP-STREAM": {"first-arrival", "last-arrival", "packet-local-hypothesis"}, "IP": {"strict", "last-arrival-hypothesis"}, "IPV6": {"strict", "last-arrival-hypothesis"}, "UDP": {"strict", "capture-boundary-hypothesis"}, "RECOGNITION": {"prefix", "staged"}}
	seen := map[string]bool{}
	for _, p := range profiles {
		valid := false
		for _, a := range allowed[protocol] {
			if p == a {
				valid = true
				break
			}
		}
		if !valid || seen[p] {
			return fmt.Errorf("unknown or duplicate %s parser profile %q", protocol, p)
		}
		seen[p] = true
	}
	return nil
}
func ResearchEvidence() []map[string]any {
	b, _ := source.ReadFile("research_evidence.json")
	out := []map[string]any{}
	_ = json.Unmarshal(b, &out)
	indices := map[string]int{}
	for i, r := range out {
		if id, ok := r["ID"].(string); ok {
			indices[id] = i
		}
	}
	for _, m := range Methods() {
		for _, reference := range m.References {
			if i, ok := indices[reference.ID]; ok {
				// Standards may be shared by multiple entries; preserve all associations.
				if ids, ok := out[i]["MethodIDs"].([]int); ok {
					found := false
					for _, id := range ids {
						if id == m.ID {
							found = true
						}
					}
					if !found {
						out[i]["MethodIDs"] = append(ids, m.ID)
					}
				}
				continue
			}
			raw, _ := json.Marshal(reference)
			var value map[string]any
			_ = json.Unmarshal(raw, &value)
			value["MethodIDs"] = []int{m.ID}
			value["FieldValidatedByMedoDPI"] = false
			value["Claims"] = []string{"Protocol definition or research context; not a current field effectiveness claim"}
			indices[reference.ID] = len(out)
			out = append(out, value)
		}
	}
	return out
}
