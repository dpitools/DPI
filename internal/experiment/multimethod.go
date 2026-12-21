package experiment

import "fmt"

// BrowserMultiMethodCompatibility describes whether a selection can be run by
// the browser live engine. A compatible plan is deliberately separate from an
// execution claim: composition availability does not prove network success.
type BrowserMultiMethodCompatibility struct {
	Status             string                    `json:"Status"`
	RequestedStrategy  string                    `json:"RequestedStrategy"`
	ProposedStrategy   string                    `json:"ProposedStrategy"`
	ExecutionAvailable bool                      `json:"ExecutionAvailable"`
	Methods            []BrowserMultiMethodEntry `json:"Methods"`
	Reasons            []string                  `json:"Reasons"`
}

type BrowserMultiMethodEntry struct {
	ID               int      `json:"ID"`
	Name             string   `json:"Name"`
	Variant          int      `json:"Variant"`
	BrowserSupported bool     `json:"BrowserSupported"`
	Operation        string   `json:"Operation"`
	Missing          []string `json:"Missing"`
}

var browserMultiMethodStrategies = map[string]bool{
	"AUTO":                                true,
	"SIMULTANEOUS_PARALLEL_ANALYSIS":      true,
	"SIMULTANEOUS_COMPATIBLE_ACTIVE":      true,
	"SIMULTANEOUS_INDEPENDENT_TEST_LANES": true,
	"SEQUENTIAL":                          true,
}

// CheckBrowserMultiMethodCompatibility evaluates a two- or three-method
// browser selection against the authoritative method registry and the actual
// single-method adapters. It fails closed until a parent/child multi-runner
// and method-specific coexistence declarations are available.
func CheckBrowserMultiMethodCompatibility(ids []int, strategy string) (BrowserMultiMethodCompatibility, error) {
	strategy = normalizeMultiMethodStrategy(strategy)
	out := BrowserMultiMethodCompatibility{
		Status:            "UNSUPPORTED",
		RequestedStrategy: strategy,
		Methods:           []BrowserMultiMethodEntry{},
		Reasons:           []string{},
	}
	if !browserMultiMethodStrategies[strategy] {
		return out, fmt.Errorf("unsupported multi-method strategy %q", strategy)
	}
	if len(ids) < 2 || len(ids) > 3 {
		return out, fmt.Errorf("select exactly two or three methods")
	}
	seen := map[int]bool{}
	for _, id := range ids {
		if seen[id] {
			return out, fmt.Errorf("method %d is selected more than once", id)
		}
		seen[id] = true
		method, err := MethodByID(id)
		if err != nil {
			return out, err
		}
		entry := BrowserMultiMethodEntry{ID: id, Name: method.Name, Variant: -1, Missing: []string{}}
		for variant := range method.Variants {
			if missing := BrowserMethodRequirements(Config{Method: id, Variant: variant}); len(missing) == 0 {
				entry.Variant = variant
				break
			}
		}
		if entry.Variant < 0 {
			entry.Missing = BrowserMethodRequirements(Config{Method: id, Variant: 0})
		} else {
			entry.BrowserSupported = true
			entry.Operation = liveOperation(id)
		}
		out.Methods = append(out.Methods, entry)
	}

	allBrowserSupported := true
	for _, method := range out.Methods {
		if !method.BrowserSupported {
			allBrowserSupported = false
			for _, missing := range method.Missing {
				out.Reasons = append(out.Reasons, fmt.Sprintf("Method %d: %s", method.ID, missing))
			}
		}
	}
	if !allBrowserSupported {
		out.Status = "MISSING_REQUIREMENTS"
		return out, nil
	}
	if strategy == "AUTO" || strategy == "SIMULTANEOUS_COMPATIBLE_ACTIVE" {
		steps := make([]ChainStep, 0, len(out.Methods))
		for _, m := range out.Methods {
			steps = append(steps, ChainStep{Method: m.ID, Variant: m.Variant})
		}
		check, err := CheckChain(steps)
		if err == nil && check.ExecutionAvailable {
			out.Status, out.ExecutionAvailable = "COMPATIBLE", true
			out.ProposedStrategy = "SIMULTANEOUS_COMPATIBLE_ACTIVE"
			out.Reasons = append(out.Reasons, "Submit ordered Chain steps with method 37 variant 2 as the browser run container. Each TLS handshake is preserved and each step is validated; network effectiveness remains unmeasured.")
			return out, nil
		}
	}

	// The current browser adapters are active ClientHello transformations.
	// They can run individually, but no registry declaration establishes safe
	// composition on one connection and there is no concurrent lane coordinator.
	if strategy == "SIMULTANEOUS_PARALLEL_ANALYSIS" {
		out.Status = "INCOMPATIBLE"
		out.Reasons = append(out.Reasons, "Selected browser adapters actively transform TLS records; passive shared-traffic analysis is not registered for these methods.")
		return out, nil
	}
	if strategy == "SIMULTANEOUS_COMPATIBLE_ACTIVE" {
		out.Status = "INCOMPATIBLE"
		out.Reasons = append(out.Reasons, "No method-specific compatibility contract validates combined transformations on the same connection.")
		return out, nil
	}

	out.ProposedStrategy = "SIMULTANEOUS_INDEPENDENT_TEST_LANES"
	if strategy == "SEQUENTIAL" {
		out.ProposedStrategy = "SEQUENTIAL"
	}
	out.Reasons = append(out.Reasons,
		"The browser live runner currently executes one method per experiment.",
		"Parent/child multi-method execution, independent method timelines, and global multi-run STOP are not implemented.",
	)
	return out, nil
}

func normalizeMultiMethodStrategy(strategy string) string {
	if strategy == "" {
		return "AUTO"
	}
	return strategy
}
