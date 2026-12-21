package experiment

import (
	"context"
	"fmt"
	"medodpi/internal/capture"
	"time"
)

func (m *Manager) runRawTCP(ctx context.Context, c Config, desc Method) (*Result, error) {
	r := &Result{ID: capture.ID(), Method: c.Method, Name: desc.Name, Config: c, Execution: "LIVE_ACTIVE", Environment: "OWNED_LINUX_LOOPBACK", ObservationMode: "CONTROLLED_LAB", Started: time.Now().UTC(), Trials: []Trial{}, Files: []string{}, Evidence: "Current candidate handshake drives raw TCP calculations. Application outcome and captured operation are separate; no middlebox effectiveness is inferred."}
	for i := 0; i < c.Trials; i++ {
		m.Mu.Lock()
		m.TrialNumber = i + 1
		m.Mu.Unlock()
		start := time.Now()
		b, e, err := runRawTCPLocal(ctx, c)
		if finishErr := c.Lifecycle.Finish(ctx, e, err); finishErr != nil {
			err = finishErr
		}
		trial := Trial{Number: i + 1, BaselineEndpoint: b, Endpoint: e, DurationMS: float64(time.Since(start).Microseconds()) / 1000, Outcome: "INCONCLUSIVE"}
		if e != nil {
			trial.Outcome = e.Outcome
		}
		r.BaselineEndpoint, r.Endpoint = b, e
		r.Trials = append(r.Trials, trial)
		r.Outcome = trial.Outcome
		r.Classification = trial.Outcome
		if err != nil {
			r.Error = err.Error()
			break
		}
		if ctx.Err() != nil {
			r.Error = ctx.Err().Error()
			break
		}
	}
	r.Live = c.Lifecycle.Report()
	r.Ended = time.Now().UTC()
	r.Assessment = Assessment{Outcome: r.Outcome, Level: "CONTROLLED_ENDPOINT", Detail: fmt.Sprintf("%d actual live trials; inspect raw packet approval and captured hashes", len(r.Trials))}
	if err := m.persistResult(ctx, r); err != nil {
		return r, err
	}
	m.Mu.Lock()
	m.Latest = r
	m.Mu.Unlock()
	return r, nil
}
