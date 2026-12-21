package experiment

import "context"

type BrowserLifecycle interface {
	RunBrowser(context.Context, Config, Method) (*Result, error)
}

// LiveLifecycle separates protocol-aware clients from capture orchestration.
// Every hook can fail closed before the next network write. Offline runs never
// install this interface and remain independent of capture privileges.
type LiveLifecycle interface {
	Begin(context.Context, string, string, bool) error
	BeforeCandidate(context.Context, *EndpointObservation) error
	Finish(context.Context, *EndpointObservation, error) error
	Report() *LiveExecution
}

func (c Config) beginBaseline(ctx context.Context, address, transport string) error {
	if c.Lifecycle != nil {
		return c.Lifecycle.Begin(ctx, address, transport, false)
	}
	return nil
}

func (c Config) beginCandidate(ctx context.Context, baseline *EndpointObservation, address, transport string) error {
	if c.Lifecycle == nil {
		return nil
	}
	if err := c.Lifecycle.BeforeCandidate(ctx, baseline); err != nil {
		return err
	}
	return c.Lifecycle.Begin(ctx, address, transport, true)
}

func (m *Manager) SetLiveStage(stage string) {
	m.Mu.Lock()
	m.Stage = stage
	m.Mu.Unlock()
}

func (m *Manager) SetLivePlan(plan LiveMethodPlan) {
	m.Mu.Lock()
	m.LivePlan = &plan
	m.Mu.Unlock()
}
