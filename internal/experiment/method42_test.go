package experiment

import (
	"context"
	"medodpi/internal/storage"
	"testing"
	"time"
)

func TestMethod42RealLoopbackMigrationAndApplicationContinuity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, datagrams, truncated, err := runDisposableMigration(ctx)
	if err != nil {
		t.Fatalf("real migration failed: %v; %+v", err, r)
	}
	if !r.EndpointHandshakeCompleted || !r.PathValidated || !r.ConnectionContinuous || !r.ApplicationContinuous || r.BeforeSHA256 != r.AfterSHA256 || len(datagrams) == 0 || truncated || len(r.ConnectionIDs) < 2 {
		t.Fatalf("missing migration evidence: %+v datagrams=%d", r, len(datagrams))
	}
	if len(r.Events) != 2 || r.Events[1].PreviousLocal == r.Events[1].LocalAddress || r.Events[1].Validation != "VALIDATED_BY_ADAPTER" {
		t.Fatal("new path was not observed by endpoint")
	}
	t.Logf("validated migration: %s -> %s; %d UDP socket observations; before/after SHA256 %s", r.Events[1].PreviousLocal, r.Events[1].LocalAddress, len(datagrams), r.BeforeSHA256)
}

func TestMethod42ManagerPersistenceConfirmationAndCancellation(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	if _, err := m.Run(Config{Method: 42, Execution: "local-endpoint", Trials: 1}); err == nil {
		t.Fatal("missing confirmation accepted")
	}
	r, err := m.Run(Config{Method: 42, Execution: "local-endpoint", Trials: 1, Confirmed: true})
	if err != nil || r.Assessment.Outcome != "PASS" || r.Migration == nil || !r.Migration.PathValidated || len(r.Artifacts) < 3 {
		t.Fatalf("manager migration: %+v %v", r, err)
	}
	if _, err := db.Get("experiment", r.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err = m.RunContext(ctx, Config{Method: 42, Execution: "local-endpoint", Trials: 1, Confirmed: true})
	if err != nil || r.Outcome != "CANCELLED" || r.Assessment.ApplicationSucceeded {
		t.Fatalf("cancelled result: %+v %v", r, err)
	}
}
