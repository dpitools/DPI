package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/capture"
	"medodpi/internal/protocol/quicengine"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Trial struct {
	Number                     int
	Outcome                    string
	Diverged                   bool
	DurationMS                 float64
	BaselineEndpoint, Endpoint *EndpointObservation        `json:",omitempty"`
	Migration                  *quicengine.MigrationResult `json:",omitempty"`
}
type Result struct {
	ID                                                           string
	Method                                                       int
	Name, Execution, Outcome, Evidence, Profile, Error           string
	Started, Ended                                               time.Time
	Config                                                       Config
	Baseline, Inspector, EndpointModel                           Model
	Trials                                                       []Trial
	Files                                                        []string
	PathContext                                                  any
	SelectedStrategy                                             int
	Type, Classification, Environment, ObservationMode, Platform string
	Analysis, BaselineAnalysis, Comparison                       any
	Compatibility                                                Compatibility
	Artifacts                                                    []Artifact
	Endpoint, BaselineEndpoint                                   *EndpointObservation `json:",omitempty"`
	Stages                                                       []Stage
	Assessment                                                   Assessment
	Scenario                                                     *ScenarioReport             `json:",omitempty"`
	Migration                                                    *quicengine.MigrationResult `json:",omitempty"`
	MethodObservations                                           any                         `json:",omitempty"`
	Live                                                         *LiveExecution              `json:",omitempty"`
	Chain                                                        *ChainResult                `json:",omitempty"`
}
type Manager struct {
	Mu              sync.Mutex
	done            chan struct{}
	closed          bool
	Root            string
	Store           *storage.Store
	cancel          context.CancelFunc
	Running         bool
	CurrentMethod   int
	Stage           string
	TrialNumber     int
	LivePlan        *LiveMethodPlan
	BrowserProgress json.RawMessage
	LivePipeline    json.RawMessage
	Latest          *Result
	PathContext     func() any
}

func NewManager(root string, s *storage.Store) *Manager { return &Manager{Root: root, Store: s} }
func WriteCapture(path string, frames []Fixture) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	w := pcapgo.NewWriterNanos(f)
	if e = w.WriteFileHeader(262144, layers.LinkTypeEthernet); e != nil {
		return e
	}
	for _, p := range frames {
		if e = w.WritePacket(p.Info, p.Bytes); e != nil {
			return e
		}
	}
	return nil
}
func (m *Manager) Run(c Config) (*Result, error) { return m.RunContext(context.Background(), c) }
func (m *Manager) RunContext(parent context.Context, c Config) (*Result, error) {
	if (c.Execution == "live" || c.Execution == "live-endpoint") && c.Lifecycle == nil {
		return nil, fmt.Errorf("live execution requires capture lifecycle orchestration; use the live API")
	}
	// The GUI and CLI expose one explicit live action. Internally it resolves
	// to the controlled endpoint adapter after compatibility validation; it
	// never silently redirects a live request to the offline simulator.
	if c.Execution == "live" {
		c.Execution = "live-endpoint"
	}
	if e := validateConfig(c); e != nil {
		return nil, e
	}
	c = defaults(c)
	compatibility, validationErr := Validate(c)
	if validationErr != nil {
		return nil, validationErr
	}
	if !compatibility.Available {
		return nil, fmt.Errorf("DEPENDENCY_UNAVAILABLE: %v", compatibility.Missing)
	}
	desc, e := MethodByID(c.Method)
	if e != nil {
		return nil, e
	}
	if c.Method <= 23 && c.Execution != "" && c.Execution != "simulation" && !(c.Execution == "live-endpoint" && rawTCPMethod(c.Method)) && c.Browser == nil {
		return nil, fmt.Errorf("live method execution is not validated: use a verified Linux response-path harness; this endpoint supports explicitly labeled offline simulation only")
	}
	if c.Trials < 1 || c.Trials > 100 {
		return nil, fmt.Errorf("trials must be 1 through 100")
	}
	if c.Method <= 23 && !validProfile(c.Profile) {
		return nil, fmt.Errorf("unknown emulator profile")
	}
	m.Mu.Lock()
	if m.Running || m.closed {
		m.Mu.Unlock()
		return nil, fmt.Errorf("an experiment is already running")
	}
	timeout := c.TimeoutMS
	if timeout == 0 {
		timeout = 30000
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Millisecond)
	m.cancel = cancel
	m.Running = true
	m.CurrentMethod = c.Method
	m.Stage = "PREPARING"
	m.LivePlan = nil
	m.BrowserProgress = nil
	m.LivePipeline = nil
	m.TrialNumber = 0
	m.done = make(chan struct{})
	m.Mu.Unlock()
	defer func() {
		cancel()
		m.Mu.Lock()
		m.Running = false
		m.cancel = nil
		close(m.done)
		m.Mu.Unlock()
	}()
	if len(c.Chain) > 0 && c.Browser == nil {
		return m.runChain(ctx, c)
	}
	if c.Browser != nil {
		if runner, ok := c.Lifecycle.(BrowserLifecycle); ok {
			return runner.RunBrowser(ctx, c, desc)
		}
		return nil, fmt.Errorf("browser run requires the integrated browser lifecycle")
	}
	if c.Execution == "live-endpoint" && rawTCPMethod(c.Method) {
		return m.runRawTCP(ctx, c, desc)
	}
	if c.Method == 42 {
		return m.method42(ctx, c, desc)
	}
	if c.Method >= 24 {
		return m.runAdvanced(ctx, c, desc)
	}
	r := &Result{ID: capture.ID(), Method: c.Method, Name: desc.Name, Type: desc.Type, Execution: "SIMULATED", Environment: "OFFLINE_MODEL", ObservationMode: "CONTROLLED_LAB", Platform: PlatformDescription(), Compatibility: compatibility, Evidence: "Deterministic packet-model trial; NO live endpoint validation; NO measured ISP effectiveness", Profile: c.Profile, Started: time.Now().UTC(), Config: c, Trials: []Trial{}, Files: []string{}, Artifacts: []Artifact{}, Stages: []Stage{}}
	artifactDir := ""
	artifactsStored := false
	defer func() {
		if artifactDir != "" && !artifactsStored {
			_ = os.RemoveAll(artifactDir)
		}
	}()
	if m.PathContext != nil {
		r.PathContext = m.PathContext()
	}
	if c.Method == 12 {
		if e = m.method12(ctx, c, r); e != nil {
			return nil, e
		}
	} else {
		baseline, e := Baseline(c)
		if e != nil {
			return nil, e
		}
		fixtures, e := Build(c)
		if e != nil {
			return nil, e
		}
		r.Baseline = Simulate(baseline, c.Profile)
		r.Inspector = Simulate(fixtures, c.Profile)
		r.EndpointModel = Simulate(fixtures, "strict")
		r.Scenario, e = AnalyzeScenario(c, baseline, fixtures)
		if e != nil {
			return nil, e
		}
		diverged := r.Inspector.StreamHash != r.EndpointModel.StreamHash || r.Inspector.Accepted != r.EndpointModel.Accepted
		r.Outcome = "SIMULATED_NO_DIVERGENCE"
		if diverged {
			r.Outcome = "SIMULATED_DIVERGENCE"
		}
		for i := 0; i < c.Trials; i++ {
			m.Mu.Lock()
			m.TrialNumber, m.Stage = i+1, "MODEL_TRIAL"
			m.Mu.Unlock()
			select {
			case <-ctx.Done():
				r.Outcome = "CANCELLED"
			default:
			}
			if ctx.Err() != nil {
				break
			}
			start := time.Now()
			a, b := Simulate(fixtures, c.Profile), Simulate(fixtures, "strict")
			r.Trials = append(r.Trials, Trial{Number: i + 1, Outcome: r.Outcome, Diverged: a.StreamHash != b.StreamHash || a.Accepted != b.Accepted, DurationMS: float64(time.Since(start).Microseconds()) / 1000})
		}
		dir := filepath.Join(m.Root, "experiments", fmt.Sprintf("method%02d", c.Method), r.ID)
		if e = os.MkdirAll(dir, 0700); e != nil {
			return nil, e
		}
		artifactDir = dir
		scenarioInput, err := fixturesPCAP(r.Scenario.Frames)
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(dir, "scenario.pcap"), scenarioInput, 0600); err != nil {
			return nil, err
		}
		r.Files = append(r.Files, "scenario.pcap")
		r.Artifacts = append(r.Artifacts, Artifact{ID: capture.ID(), Name: "scenario.pcap", SHA256: hashBytes(scenarioInput), MediaType: "application/vnd.tcpdump.pcap", Coverage: "Scheduled synthetic handshake, experiment and control; no measured endpoint responses", Bytes: int64(len(scenarioInput))})
		for name, f := range map[string][]Fixture{"baseline.pcap": baseline, "experiment.pcap": fixtures} {
			if e = WriteCapture(filepath.Join(dir, name), f); e != nil {
				return nil, e
			}
			r.Files = append(r.Files, name)
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			r.Artifacts = append(r.Artifacts, Artifact{ID: capture.ID(), Name: name, SHA256: hashBytes(data), MediaType: "application/vnd.tcpdump.pcap", Coverage: "Synthetic packet fixture; no endpoint delivery is inferred", Bytes: int64(len(data))})
		}
		r.Assessment = Assessment{Outcome: "INCONCLUSIVE", Level: "SIMULATOR", Detail: "Named model observations and state transitions; no real endpoint acceptance is inferred.", BaselineCandidate: compareObservations("EMULATOR", r.Inspector, r.EndpointModel)}
	}
	if ctx.Err() != nil {
		r.Outcome = "CANCELLED"
		r.Assessment.Outcome = "CANCELLED"
	}
	if c.Method == 12 {
		r.Assessment = Assessment{Outcome: "PASS", Level: "SIMULATED_SELECTION", Detail: "Selected a compatible recent model result; no endpoint or field outcome is implied."}
	}
	r.Classification = r.Outcome
	r.Ended = time.Now().UTC()
	if e = m.persistResult(ctx, r); e != nil {
		return nil, e
	}
	artifactsStored = true
	m.Mu.Lock()
	m.Latest = r
	m.Mu.Unlock()
	return r, nil
}

// A successful transaction is the completion boundary. If cancellation aborts
// acquisition or the transaction, retain the partial evidence with a cancelled
// terminal state instead of committing the earlier successful classification.
func (m *Manager) persistResult(ctx context.Context, r *Result, extra ...storage.Record) error {
	m.Mu.Lock()
	m.Stage = "storage/WRITING"
	m.Mu.Unlock()
	records := append([]storage.Record{{Kind: "experiment", ID: r.ID, Body: r}}, extra...)
	err := m.Store.PutBatchContext(ctx, records)
	if err == nil || ctx.Err() == nil {
		return err
	}
	r.Outcome, r.Classification, r.Assessment.Outcome = "CANCELLED", "CANCELLED", "CANCELLED"
	r.Assessment.ApplicationSucceeded = false
	r.Assessment.Detail = "Experiment cancelled before its result committed; retained trials and endpoint observations are partial evidence."
	// Saving a cancelled record must not inherit the cancelled run context or
	// wait indefinitely for unavailable storage during application shutdown.
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Store.PutBatchContext(saveCtx, records)
}
func (m *Manager) Cancel() {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
}

// CancelAndWait acknowledges STOP after the current run releases its resources.
func (m *Manager) CancelAndWait(ctx context.Context) error {
	m.Mu.Lock()
	cancel, done := m.cancel, m.done
	if cancel != nil {
		cancel()
	}
	m.Mu.Unlock()
	if cancel == nil || done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) Status() map[string]any {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	return map[string]any{"Running": m.Running, "Method": m.CurrentMethod, "Stage": m.Stage, "Trial": m.TrialNumber, "Plan": m.LivePlan, "BrowserRun": m.BrowserProgress, "Pipeline": m.LivePipeline}
}

func (m *Manager) SetLivePipeline(p []PipelineStage) {
	b, err := json.Marshal(p)
	if err != nil {
		return
	}
	m.Mu.Lock()
	m.LivePipeline = b
	m.Mu.Unlock()
}

func (m *Manager) SetBrowserProgress(value any) {
	b, err := json.Marshal(value)
	if err != nil {
		return
	}
	m.Mu.Lock()
	m.BrowserProgress = b
	m.Mu.Unlock()
}

func (m *Manager) Close() {
	m.Mu.Lock()
	m.closed = true
	cancel, done := m.cancel, m.done
	m.Mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
