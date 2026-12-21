package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"medodpi/internal/capture"
	"os"
	"path/filepath"
	"time"
)

// method42 runs an actual local migration; an offline fixture cannot substitute
// for authenticated path validation and continuity on the same connection.
func (m *Manager) method42(parent context.Context, c Config, desc Method) (*Result, error) {
	if (c.Execution != "local-endpoint" && c.Execution != "live-endpoint") || !c.Confirmed {
		return nil, fmt.Errorf("method 42 requires confirmed local-endpoint mode")
	}
	if c.Input != "" || c.InputBase64 != "" || c.Variant != 0 {
		return nil, fmt.Errorf("migration uses its own controlled endpoint and supports variant 0 only")
	}
	timeout := c.TimeoutMS
	if timeout == 0 {
		timeout = 15000
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	r := &Result{ID: capture.ID(), Method: 42, Name: desc.Name, Type: desc.Type, Config: c, Execution: "LOCAL_ENDPOINT", Environment: "DISPOSABLE_LOOPBACK_ENDPOINT", ObservationMode: "CONTROLLED_LAB", Platform: PlatformDescription(), Compatibility: CheckCompatibility(42, "local-endpoint"), Started: time.Now().UTC(), Trials: []Trial{}, Artifacts: []Artifact{}, Files: []string{}, Stages: []Stage{}, Evidence: "Real QUICv1/TLS1.3 loopback handshake, path validation and application continuity. No censorship or public network measurement."}
	if m.PathContext != nil {
		r.PathContext = m.PathContext()
	}
	dir := filepath.Join(m.Root, "experiments", "method42", r.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	stored := false
	defer func() {
		if !stored {
			_ = os.RemoveAll(dir)
		}
	}()
	save := func(name, coverage string, value any) error {
		b, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			return err
		}
		r.Files = append(r.Files, name)
		r.Artifacts = append(r.Artifacts, Artifact{ID: capture.ID(), Name: name, SHA256: hashBytes(b), MediaType: "application/json", Coverage: coverage, Bytes: int64(len(b))})
		return nil
	}
	r.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
	for trial := 0; trial < c.Trials; trial++ {
		if ctx.Err() != nil {
			r.Outcome = "CANCELLED"
			break
		}
		m.Mu.Lock()
		m.Stage, m.TrialNumber = "QUIC_HANDSHAKE_PATH_VALIDATION", trial+1
		m.Mu.Unlock()
		start := time.Now()
		migration, datagrams, truncated, err := runDisposableMigration(ctx, c)
		r.Migration = &migration
		t := Trial{Number: trial + 1, DurationMS: float64(time.Since(start).Microseconds()) / 1000, Outcome: "APPLICATION_REQUEST_SUCCEEDED", Migration: &migration}
		endpoint := func(hash string, duration float64) *EndpointObservation {
			outcome := "INCONCLUSIVE"
			if hash == hashBytes([]byte(localResponse)) {
				outcome = "APPLICATION_REQUEST_SUCCEEDED"
			}
			return &EndpointObservation{Implementation: "quic-go disposable migration peer", Version: "v0.62.0", HandshakeComplete: migration.EndpointHandshakeCompleted, ProtocolAccepted: migration.EndpointHandshakeCompleted, ApplicationSucceeded: hash == hashBytes([]byte(localResponse)), ResponseSHA256: hash, ExpectedResponseSHA256: hashBytes([]byte(localResponse)), DurationMS: duration, Outcome: outcome}
		}
		r.BaselineEndpoint = endpoint(migration.BeforeSHA256, migration.ApplicationRoundTripBeforeMS)
		r.Endpoint = endpoint(migration.AfterSHA256, migration.ApplicationRoundTripAfterMS)
		if len(migration.Events) > 0 {
			r.Endpoint.Address = migration.Events[len(migration.Events)-1].PeerAddress
			r.BaselineEndpoint.Address = r.Endpoint.Address
		}
		if err != nil {
			r.Error = err.Error()
			r.Outcome = "INCONCLUSIVE"
			t.Outcome = r.Outcome
			r.Endpoint.Error = err.Error()
			r.Endpoint.Outcome = "INCONCLUSIVE"
		}
		r.Endpoint.MethodEvidence = &quicMigrationEvidence{migration.PathValidated, migration.ConnectionContinuous, migration.ApplicationContinuous}
		if c.Lifecycle != nil {
			if finishErr := c.Lifecycle.Finish(ctx, r.Endpoint, err); finishErr != nil {
				err = finishErr
				r.Error = finishErr.Error()
				r.Outcome = "INCONCLUSIVE"
				t.Outcome = r.Outcome
			}
		}
		t.Endpoint, t.BaselineEndpoint = r.Endpoint, r.BaselineEndpoint
		r.Trials = append(r.Trials, t)
		if err := save(fmt.Sprintf("trial-%03d-migration.json", trial+1), "Actual transport path-validation and application observations", migration); err != nil {
			return nil, err
		}
		if err := save(fmt.Sprintf("trial-%03d-udp-socket-observations.json", trial+1), "Actual encrypted UDP payloads at client sockets; no IP/Ethernet wire capture", map[string]any{"Datagrams": datagrams, "Truncated": truncated}); err != nil {
			return nil, err
		}
		if err != nil {
			break
		}
	}
	if c.Lifecycle != nil {
		r.Live = c.Lifecycle.Report()
		r.Execution = "LIVE_ACTIVE"
	}
	r.Ended = time.Now().UTC()
	r.Classification = r.Outcome
	r.Assessment = Assessment{Outcome: "INCONCLUSIVE", Level: "LOCAL_ENDPOINT", EndpointMeasured: len(r.Trials) > 0, Detail: r.Evidence}
	if r.Outcome == "APPLICATION_REQUEST_SUCCEEDED" && len(r.Trials) == c.Trials {
		r.Assessment.Outcome = "PASS"
		r.Assessment.ApplicationSucceeded = true
	}
	if ctx.Err() != nil {
		r.Outcome, r.Classification, r.Assessment.Outcome = "CANCELLED", "CANCELLED", "CANCELLED"
	}
	if err := save("configuration.json", "Exact non-secret experiment configuration", c); err != nil {
		return nil, err
	}
	if err := m.persistResult(ctx, r); err != nil {
		return nil, err
	}
	stored = true
	m.Mu.Lock()
	m.Latest = r
	m.Mu.Unlock()
	return r, nil
}
