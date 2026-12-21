package experiment

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stoppingBrowser struct {
	LiveLifecycle
	started, cancelled, release chan struct{}
}

func (b *stoppingBrowser) RunBrowser(ctx context.Context, _ Config, _ Method) (*Result, error) {
	close(b.started)
	<-ctx.Done()
	close(b.cancelled)
	<-b.release
	return &Result{Outcome: "CANCELLED"}, nil
}

func TestStopWaitsForCleanupAndAllowsNextExperiment(t *testing.T) {
	b := &stoppingBrowser{started: make(chan struct{}), cancelled: make(chan struct{}), release: make(chan struct{})}
	m := NewManager(t.TempDir(), nil)
	defer m.Close()
	defer close(b.release)
	finished := make(chan error, 1)
	go func() {
		_, err := m.RunContext(context.Background(), Config{Method: 37, Variant: 1, Trials: 1, Execution: "live", Confirmed: true, Browser: &BrowserConfig{Browser: "manual", Authorized: true}, Lifecycle: b})
		finished <- err
	}()
	select {
	case <-b.started:
	case err := <-finished:
		t.Fatalf("run did not start: %v", err)
	case <-time.After(time.Second):
		t.Fatal("run did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := m.CancelAndWait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("STOP acknowledged before cleanup: %v", err)
	}
	select {
	case <-b.cancelled:
	default:
		t.Fatal("STOP did not cancel the run")
	}
	// Let cleanup complete, then a second STOP must return with Running=false.
	b.release <- struct{}{}
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := m.CancelAndWait(ctx2); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if m.Status()["Running"] != false {
		t.Fatal("STOP left the manager running")
	}
	if _, err := m.RunContext(context.Background(), Config{Method: 37, Variant: 1, Trials: 1, Execution: "live", Confirmed: true, Browser: &BrowserConfig{Browser: "manual", Authorized: true}, Lifecycle: &browserChainDispatch{}}); err != nil {
		t.Fatalf("cannot start next experiment: %v", err)
	}
}
