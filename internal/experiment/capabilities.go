package experiment

import "fmt"

// MethodCapability describes the execution paths that exist for one registered
// method. Availability is mode- and variant-specific; a packet fixture or
// parser replay never implies that a wire adapter exists.
type MethodCapability struct {
	ID                   int
	Name, Role, Protocol string
	Variants             []string
	Modes                []ModeCapability
	EvidenceBoundary     string
}

type ModeCapability struct {
	Mode                string
	Available           bool
	SupportedVariants   []int
	VariantRequirements []VariantRequirement
	Requirements        []string
	EvidenceBoundary    string
}

type VariantRequirement struct {
	Variant   int
	Name      string
	Available bool
	Missing   []string
}

// CapabilityMatrix returns a fresh report derived from the authoritative
// registry and each mode's existing validators. It intentionally excludes
// arbitrary public-network execution: these are controlled and offline modes.
func CapabilityMatrix() []MethodCapability {
	methods := Methods()
	rows := make([]MethodCapability, 0, len(methods))
	modeNames := []string{"simulation", "offline", "local-endpoint", "live", "browser-live"}
	for _, method := range methods {
		variants := append([]string(nil), method.Variants...)
		if len(variants) == 0 {
			variants = []string{"Default"}
		}
		row := MethodCapability{
			ID: method.ID, Name: method.Name, Role: method.Role, Protocol: method.Protocol,
			Variants:         variants,
			EvidenceBoundary: "Capability is not a result. Simulation, parser analysis, controlled endpoint behavior, browser load, and field effectiveness remain separate evidence.",
		}
		for _, mode := range modeNames {
			entry := ModeCapability{Mode: mode, SupportedVariants: []int{}, VariantRequirements: []VariantRequirement{}, Requirements: []string{}, EvidenceBoundary: capabilityEvidenceBoundary(mode)}
			missingSet := map[string]bool{}
			for variant := range variants {
				missing := capabilityMissing(method.ID, variant, mode)
				vr := VariantRequirement{Variant: variant, Name: variants[variant], Available: len(missing) == 0, Missing: missing}
				entry.VariantRequirements = append(entry.VariantRequirements, vr)
				if vr.Available {
					entry.SupportedVariants = append(entry.SupportedVariants, variant)
				} else {
					for _, reason := range missing {
						if !missingSet[reason] {
							missingSet[reason] = true
							entry.Requirements = append(entry.Requirements, reason)
						}
					}
				}
			}
			entry.Available = len(entry.SupportedVariants) > 0
			row.Modes = append(row.Modes, entry)
		}
		rows = append(rows, row)
	}
	return rows
}

func capabilityMissing(method, variant int, mode string) []string {
	config := Config{Method: method, Variant: variant, Trials: 1, Confirmed: true, Profile: "permissive"}
	switch mode {
	case "simulation", "offline", "local-endpoint", "live":
		config.Execution = mode
		check := CheckCompatibility(method, mode)
		missing := append([]string(nil), check.Missing...)
		if mode == "live" {
			missing = append(missing, LiveRequirements(config)...)
		}
		return uniqueCapabilityReasons(missing)
	case "browser-live":
		return BrowserMethodRequirements(config)
	default:
		return []string{fmt.Sprintf("unsupported capability mode %q", mode)}
	}
}

func uniqueCapabilityReasons(reasons []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		if reason == "" || seen[reason] {
			continue
		}
		seen[reason] = true
		out = append(out, reason)
	}
	return out
}

func capabilityEvidenceBoundary(mode string) string {
	switch mode {
	case "simulation":
		return "Named model behavior only; no network packets or endpoint response are measured."
	case "offline":
		return "Generated or supplied artifacts are analyzed offline; no network packets are sent."
	case "local-endpoint":
		return "A disposable loopback endpoint is measured; results apply only to that local implementation."
	case "live":
		return "The registered capture-gated adapter is restricted to its controlled endpoint; no public-network filtering effectiveness is inferred."
	case "browser-live":
		return "Browser and method observations are scoped to the explicitly authorized endpoint; page load does not establish DPI causation."
	default:
		return "No evidence boundary is registered for this mode."
	}
}
