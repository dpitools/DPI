package experiment

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"sort"
	"time"

	"medodpi/internal/capture"
)

const MaxChainSteps = 16

type ChainStep struct {
	Method  int
	Variant int
}

type ChainEntry struct {
	Index   int
	Method  int
	Variant int
	Name    string
	Missing []string
}

type ChainCompatibility struct {
	Status             string
	ExecutionAvailable bool
	Steps              []ChainEntry
	Reasons            []string
	ConnectionScope    string
}

// CheckChain preserves order and duplicates. Only transcript-preserving TLS
// record operations have a composition contract in this loopback adapter.
func CheckChain(steps []ChainStep) (ChainCompatibility, error) {
	out := ChainCompatibility{Status: "COMPATIBLE", ExecutionAvailable: true, Steps: []ChainEntry{}, Reasons: []string{}, ConnectionScope: "Ordered TLS record operations on the same ClientHello. Available in the browser live path and the application-owned loopback TLS endpoint."}
	if len(steps) < 2 || len(steps) > MaxChainSteps {
		return out, fmt.Errorf("select 2 through %d ordered method steps", MaxChainSteps)
	}
	for i, step := range steps {
		m, err := MethodByID(step.Method)
		if err != nil {
			return out, err
		}
		if step.Variant < 0 || step.Variant >= len(m.Variants) {
			return out, fmt.Errorf("step %d: invalid variant for method %d", i+1, step.Method)
		}
		entry := ChainEntry{Index: i + 1, Method: m.ID, Variant: step.Variant, Name: m.Name, Missing: []string{}}
		switch step.Method {
		case 7, 37, 38, 39:
			entry.Missing = append(entry.Missing, BrowserMethodRequirements(Config{Method: m.ID, Variant: step.Variant})...)
		default:
			entry.Missing = append(entry.Missing, "No same-connection composition contract for this method in the TLS record adapter")
			if m.Role == "server" {
				entry.Missing = append(entry.Missing, "Requires a controlled server response-path adapter; a client TLS record transform cannot execute this operation")
			}
			if step.Method == 21 {
				entry.Missing = append(entry.Missing, "FIN consumes sequence space and closes the sending direction; later request writes cannot assume an open stream")
			}
			if step.Method == 25 {
				entry.Missing = append(entry.Missing, "Changes HTTP authority fields; this adapter transforms encrypted-client TLS record framing only")
			}
		}
		if len(entry.Missing) > 0 {
			out.ExecutionAvailable = false
			out.Status = "MISSING_REQUIREMENTS"
			for _, reason := range entry.Missing {
				out.Reasons = append(out.Reasons, fmt.Sprintf("Step %d (method %d): %s", i+1, m.ID, reason))
			}
		}
		out.Steps = append(out.Steps, entry)
	}
	return out, nil
}

type ChainObservation struct {
	Index, Method, Variant    int
	InputSHA256, OutputSHA256 string
	RecordLengths             []int
	Changed                   bool
}

// ComposeTLSChain retains all earlier record boundaries. Later fragmenters
// can split records further; version operations update headers at their step.
// Every stage is checked against the unchanged authenticated handshake bytes.
func ComposeTLSChain(steps []ChainStep, original []byte) ([]byte, []ChainObservation, error) {
	check, err := CheckChain(steps)
	if err != nil {
		return nil, nil, err
	}
	if !check.ExecutionAvailable {
		return nil, nil, fmt.Errorf("incompatible method chain: %v", check.Reasons)
	}
	if len(original) < 9 || len(original) > 16389 || original[0] != 22 || int(binary.BigEndian.Uint16(original[3:5])) != len(original)-5 {
		return nil, nil, fmt.Errorf("chain requires one complete captured ClientHello record")
	}
	hello := original[5:]
	current := append([]byte(nil), original...)
	observations := []ChainObservation{}
	for i, step := range steps {
		c := Config{Method: step.Method, Variant: step.Variant}
		plan, e := CalculateBrowserTLS(c, original)
		if e != nil {
			return nil, observations, e
		}
		if e = ValidateBrowserTLS(c, plan); e != nil {
			return nil, observations, e
		}
		// Union the existing and newly requested boundaries in handshake space.
		boundaries := map[int]bool{len(hello): true}
		positions, versions := []int{}, []uint16{}
		for pos, logical := 0, 0; pos < len(current); {
			n := int(binary.BigEndian.Uint16(current[pos+3 : pos+5]))
			logical += n
			boundaries[logical] = true
			positions = append(positions, logical)
			versions = append(versions, binary.BigEndian.Uint16(current[pos+1:pos+3]))
			pos += 5 + n
		}
		logical := 0
		for _, n := range plan.RecordLengths {
			logical += n
			boundaries[logical] = true
		}
		ends := make([]int, 0, len(boundaries))
		for end := range boundaries {
			ends = append(ends, end)
		}
		sort.Ints(ends)
		if len(ends) > 12000 {
			return nil, observations, fmt.Errorf("chain exceeds record bound")
		}
		next, lengths := []byte{}, []int{}
		start, previous := 0, 0
		for record, end := range ends {
			for positions[previous] <= start {
				previous++
			}
			version := versions[previous]
			if step.Method == 38 {
				version = 0x0303
				if step.Variant == 2 || step.Variant == 0 && record%2 == 0 {
					version = 0x0301
				}
			}
			n := end - start
			next = append(next, 22, byte(version>>8), byte(version), byte(n>>8), byte(n))
			next = append(next, hello[start:end]...)
			lengths = append(lengths, n)
			start = end
		}
		if len(next) > 256*1024 {
			return nil, observations, fmt.Errorf("chain exceeds byte bound")
		}
		var reconstructed []byte
		for pos := 0; pos < len(next); {
			n := int(binary.BigEndian.Uint16(next[pos+3 : pos+5]))
			reconstructed = append(reconstructed, next[pos+5:pos+5+n]...)
			pos += 5 + n
		}
		if !bytes.Equal(reconstructed, hello) {
			return nil, observations, fmt.Errorf("step %d changed handshake transcript", i+1)
		}
		observations = append(observations, ChainObservation{Index: i + 1, Method: step.Method, Variant: step.Variant, InputSHA256: hashBytes(current), OutputSHA256: hashBytes(next), RecordLengths: lengths, Changed: !bytes.Equal(current, next)})
		current = next
	}
	return current, observations, nil
}

// ValidateTLSChain checks the composed wire independently of the composition
// loop. Each method's standalone rule is independently validated first; the
// final wire must retain their boundary union and the last version operation.
func ValidateTLSChain(steps []ChainStep, original, candidate []byte) error {
	check, err := CheckChain(steps)
	if err != nil {
		return err
	}
	if !check.ExecutionAvailable || len(original) < 9 || len(candidate) > 256*1024 {
		return fmt.Errorf("invalid TLS chain input or composition requirements")
	}
	hello := original[5:]
	ends := map[int]bool{len(hello): true}
	versions := make([]uint16, len(hello))
	for i := range versions {
		versions[i] = binary.BigEndian.Uint16(original[1:3])
	}
	for _, step := range steps {
		config := Config{Method: step.Method, Variant: step.Variant}
		plan, e := CalculateBrowserTLS(config, original)
		if e != nil {
			return e
		}
		if e = ValidateBrowserTLS(config, plan); e != nil {
			return e
		}
		end := 0
		for _, n := range plan.RecordLengths {
			end += n
			ends[end] = true
		}
		if step.Method == 38 {
			start, record := 0, 0
			for pos := 1; pos <= len(hello); pos++ {
				if !ends[pos] {
					continue
				}
				version := uint16(0x0303)
				if step.Variant == 2 || step.Variant == 0 && record%2 == 0 {
					version = 0x0301
				}
				for i := start; i < pos; i++ {
					versions[i] = version
				}
				start, record = pos, record+1
			}
		}
	}
	logical, records := 0, 0
	for pos := 0; pos < len(candidate); {
		if pos+5 > len(candidate) || candidate[pos] != 22 || logical >= len(hello) {
			return fmt.Errorf("invalid composed TLS record")
		}
		n := int(binary.BigEndian.Uint16(candidate[pos+3 : pos+5]))
		if n < 1 || pos+5+n > len(candidate) || logical+n > len(hello) || !ends[logical+n] || binary.BigEndian.Uint16(candidate[pos+1:pos+3]) != versions[logical] || !bytes.Equal(candidate[pos+5:pos+5+n], hello[logical:logical+n]) {
			return fmt.Errorf("composed TLS record changed the transcript, boundaries or version rule")
		}
		logical, records, pos = logical+n, records+1, pos+5+n
	}
	if logical != len(hello) || records != len(ends) {
		return fmt.Errorf("composed TLS records omitted required bytes or boundaries")
	}
	return nil
}

func validateChainConfig(c Config) error {
	check, err := CheckChain(c.Chain)
	if err != nil {
		return err
	}
	if !check.ExecutionAvailable {
		return fmt.Errorf("incompatible method chain: %v", check.Reasons)
	}
	if c.Browser != nil {
		if (c.Execution != "live" && c.Execution != "live-endpoint") || !c.Confirmed || !c.Browser.Authorized || c.Browser.Baseline || c.Trials != 1 || c.Method != 37 || c.Variant != 2 || c.Input != "" || c.InputBase64 != "" || c.TCPResearch != nil {
			return fmt.Errorf("browser chains require one authorized live trial, method 37 variant 2 as the chain container, and captured browser input")
		}
		return validateConfig(c)
	}
	if c.Execution != "local-endpoint" || !c.Confirmed || c.Browser != nil || c.Lifecycle != nil || c.Trials != 1 || c.Method != 37 || c.Variant != 2 || c.Input != "" || c.InputBase64 != "" || c.Hostname != "" && c.Hostname != "example.test" || c.LiveTarget != "" || c.LiveInterface != "" || c.LiveFilter != "" || c.NetworkMode != "" || c.Transport != "" || c.TCPResearch != nil {
		return fmt.Errorf("method chains require one confirmed local-endpoint trial using the app-owned TLS endpoint; custom targets, browser and live paths are unsupported")
	}
	return validateConfig(c)
}

func (m *Manager) runChain(ctx context.Context, c Config) (*Result, error) {
	check, err := CheckChain(c.Chain)
	if err != nil {
		return nil, err
	}
	r := &Result{ID: capture.ID(), Method: 37, Name: "Ordered method chain on one loopback TCP connection", Config: c, Execution: "LOCAL_ENDPOINT", Environment: "DISPOSABLE_LOOPBACK_ENDPOINT", ObservationMode: "CONTROLLED_LAB", Started: time.Now().UTC(), Trials: []Trial{}, Files: []string{}, Chain: &ChainResult{Compatibility: check, Steps: []ChainObservation{}}, Evidence: "Ordered record transforms apply to one candidate TCP connection. A separate baseline connection measures the local TLS endpoint. No browser, VPN, packet capture or DPI effectiveness is measured."}
	baseline, candidate, runErr := runTLSLocal(ctx, c)
	r.BaselineEndpoint, r.Endpoint = baseline, candidate
	r.Outcome = "ENDPOINT_REJECTED"
	if candidate != nil {
		r.Outcome = candidate.Outcome
		if evidence, ok := candidate.MethodEvidence.(*ChainResult); ok {
			r.Chain = evidence
			r.Chain.Compatibility = check
		}
	}
	if runErr != nil {
		r.Error = runErr.Error()
	}
	r.Assessment = Assessment{Outcome: "FAIL", Level: "CONTROLLED_TLS_ENDPOINT", EndpointMeasured: candidate != nil, Detail: r.Evidence}
	if baseline != nil && baseline.ApplicationSucceeded && candidate != nil && candidate.ApplicationSucceeded && len(r.Chain.Steps) == len(c.Chain) {
		r.Assessment.Outcome = "PASS"
		r.Assessment.ApplicationSucceeded = true
	}
	if ctx.Err() != nil {
		r.Outcome = "CANCELLED"
		r.Assessment.Outcome = "CANCELLED"
		r.Assessment.ApplicationSucceeded = false
	}
	r.Classification = r.Outcome
	r.Ended = time.Now().UTC()
	r.Trials = append(r.Trials, Trial{Number: 1, Outcome: r.Outcome, BaselineEndpoint: baseline, Endpoint: candidate, DurationMS: float64(r.Ended.Sub(r.Started).Microseconds()) / 1000})
	if err = m.persistResult(ctx, r); err != nil {
		return r, err
	}
	m.Mu.Lock()
	m.Latest = r
	m.Mu.Unlock()
	return r, nil
}

type ChainResult struct {
	Compatibility  ChainCompatibility
	Client, Server string
	Steps          []ChainObservation
}
