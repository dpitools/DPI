package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"medodpi/internal/experiment"
)

func TestBrowserStopDuringStorageRetainsCancelledResult(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	connection, err := s.Store.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &browserRun{s: s, r: &experiment.Result{ID: "cancel-at-storage", Outcome: "COMPLETED", Live: &experiment.LiveExecution{Status: "COMPLETED", Pipeline: []experiment.PipelineStage{{Name: "DISPLAY RESULTS", State: "RUNNING"}}}, Assessment: experiment.Assessment{Outcome: "PASS", ApplicationSucceeded: true}}}
	finished := make(chan error, 1)
	go func() { finished <- b.persistResult(ctx) }()
	deadline := time.After(time.Second)
	for s.Store.DB.Stats().WaitCount == 0 {
		select {
		case <-deadline:
			t.Fatal("browser did not reach storage")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	// Wait until the cancelled transaction releases its connection request.
	// Keep the connection held until cancellation has actually interrupted it.
	deadline = time.After(time.Second)
	for s.Store.DB.Stats().WaitDuration == 0 {
		select {
		case <-deadline:
			t.Fatal("STOP did not interrupt browser storage acquisition")
		case <-time.After(time.Millisecond):
		}
	}
	connection.Close()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("browser did not finalize after STOP")
	}
	raw, err := s.Store.Get("experiment", b.r.ID)
	if err != nil {
		t.Fatal(err)
	}
	var result experiment.Result
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "CANCELLED" || result.Classification != "CANCELLED" || result.Live.Status != "CANCELLED" || result.Assessment.ApplicationSucceeded || result.Assessment.Outcome != "CANCELLED" || result.Live.Pipeline[0].State != "CANCELLED" {
		t.Fatalf("STOP persisted a successful browser result: %s", raw)
	}
}
