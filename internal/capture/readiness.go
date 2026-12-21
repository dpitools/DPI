package capture

import (
	"context"
	"fmt"
)

// WaitReady waits for a real PCAP header from the running backend. Starting a
// process alone is not evidence that capture permissions or the BPF succeeded.
func (m *Manager) WaitReady(ctx context.Context) error {
	m.Mu.RLock()
	ready, done, state, message := m.ready, m.done, m.stats.State, m.stats.Error
	m.Mu.RUnlock()
	if ready == nil && state == "capturing" {
		return nil
	}
	if ready == nil || done == nil {
		return fmt.Errorf("capture is not ready: %s %s", state, message)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		status := m.Status()
		return fmt.Errorf("capture ended before transmission: %s %s", status.State, status.Error)
	case <-ready:
		status := m.Status()
		if status.State != "capturing" {
			return fmt.Errorf("capture stopped before transmission: %s", status.Error)
		}
		return nil
	}
}
