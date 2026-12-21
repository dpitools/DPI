package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// method12 selects only compatible, complete, fresh measurements. It ranks
// divergence fractions, not raw counts, and never treats a selection as a
// measured censorship bypass or emits a forged packet of its own.
func (m *Manager) method12(ctx context.Context, c Config, r *Result) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	history, e := m.Store.ListSince("experiment", time.Now().Add(-time.Hour))
	if e != nil {
		return e
	}
	best := -1.0
	now := time.Now()
	for _, raw := range history {
		if err := ctx.Err(); err != nil {
			return err
		}
		var x Result
		if json.Unmarshal(raw, &x) != nil || x.Method == 12 || x.Method < 1 || x.Method > MethodCount || x.Config.Method != x.Method || x.Profile != c.Profile || len(x.Trials) == 0 || x.Config.Trials != len(x.Trials) || x.Ended.IsZero() || x.Ended.After(now) || now.Sub(x.Ended) > time.Hour {
			continue
		}
		if x.Method <= 23 {
			if x.Execution != "SIMULATED" || x.Outcome != "SIMULATED_DIVERGENCE" && x.Outcome != "SIMULATED_NO_DIVERGENCE" {
				continue
			}
		} else if x.Execution != "OFFLINE_ANALYSIS" || x.Outcome != "PARSER_DIFFERENCE_DETECTED" && x.Outcome != "INPUT_GENERATED" {
			continue
		}
		trialValid, diverged := true, 0
		for i, trial := range x.Trials {
			if trial.Number != i+1 || trial.Outcome != x.Outcome || trial.DurationMS < 0 {
				trialValid = false
				break
			}
			if trial.Diverged {
				diverged++
			}
		}
		if !trialValid || (x.Outcome == "SIMULATED_DIVERGENCE" || x.Outcome == "PARSER_DIFFERENCE_DETECTED") != (diverged > 0) {
			continue
		}
		candidate, _ := MethodByID(x.Method)
		protocol := c.Protocol
		if protocol == "" {
			protocol = "TCP"
		}
		if candidate.Protocol != protocol {
			continue
		}
		storedConfig := defaults(x.Config)
		if storedConfig.Profile != x.Profile || storedConfig.Seq != c.Seq || storedConfig.Ack != c.Ack || storedConfig.Window != c.Window || storedConfig.Scale != c.Scale || storedConfig.TSval != c.TSval || storedConfig.Payload != c.Payload || storedConfig.Input != c.Input || storedConfig.InputBase64 != c.InputBase64 || storedConfig.Hostname != c.Hostname || storedConfig.Transport != c.Transport || storedConfig.ObservationMode != c.ObservationMode || storedConfig.Variant != c.Variant || storedConfig.Padding != c.Padding || storedConfig.SegmentSize != c.SegmentSize || !slices.Equal(storedConfig.ParserProfiles, c.ParserProfiles) {
			continue
		}
		mode := "offline"
		if x.Method <= 23 {
			mode = "simulation"
		}
		compatible := CheckCompatibility(x.Method, mode)
		if !compatible.Available {
			continue
		}
		fraction := float64(diverged) / float64(len(x.Trials))
		if fraction > best {
			best = fraction
			r.SelectedStrategy = x.Method
		}
	}
	if best < 0 {
		return fmt.Errorf("no matching current lab-model results; run candidate methods first")
	}
	r.Outcome = "SIMULATED_SELECTION"
	r.Evidence += "; selected only from matching simulated profile measurements younger than one hour"
	return nil
}
