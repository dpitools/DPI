package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"medodpi/internal/storage"
	"strings"
	"testing"
	"time"
)

func TestExplicitZeroConfigAndPacketBounds(t *testing.T) {
	var c Config
	if e := json.Unmarshal([]byte(`{"Method":3,"Seq":0,"Ack":0,"Window":0,"TSval":0,"Payload":"","Trials":0}`), &c); e != nil {
		t.Fatal(e)
	}
	d := defaults(c)
	if d.Seq != 0 || d.Ack != 0 || d.Window != 0 || d.TSval != 0 || d.Payload != "" || d.Trials != 0 {
		t.Fatal("explicit zeros replaced")
	}
	if _, e := Build(Config{Method: 3, Payload: strings.Repeat("x", 65536)}); e == nil {
		t.Fatal("IPv4 overflow accepted")
	}
	if _, e := Build(Config{Method: 1, Scale: 15}); e == nil {
		t.Fatal("invalid scale accepted")
	}
	if _, e := Encode([]Spec{{Payload: make([]byte, 65536)}}); e == nil {
		t.Fatal("encoder overflow accepted")
	}
}
func TestOverlapHashRepresentsLogicalPolicy(t *testing.T) {
	frames, e := Encode([]Spec{
		{Seq: 1001, Ack: 5001, Flags: "PA", Window: 100, TTL: 64, Payload: []byte("FIRST")},
		{Seq: 1001, Ack: 5001, Flags: "PA", Window: 100, TTL: 64, Payload: []byte("LATER")},
	})
	if e != nil {
		t.Fatal(e)
	}
	first, last := Simulate(frames, "permissive"), Simulate(frames, "last-arrival")
	if first.StreamHash == last.StreamHash || first.Stream[0].Text == last.Stream[0].Text {
		t.Fatal("overlap policies hidden by arrival-byte hashing")
	}
}
func TestAdaptiveSelectionNormalizesTrialsAndExcludesInvalidHistory(t *testing.T) {
	dir := t.TempDir()
	db, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for _, v := range []struct {
		id                      string
		method, total, diverged int
		outcome                 string
	}{
		{"many", 3, 100, 10, "SIMULATED_DIVERGENCE"}, {"better", 2, 2, 2, "SIMULATED_DIVERGENCE"}, {"cancelled", 4, 1, 1, "CANCELLED"},
	} {
		r := Result{Config: defaults(Config{Method: v.method, Profile: "permissive", Trials: v.total}), ID: v.id, Method: v.method, Profile: "permissive", Execution: "SIMULATED", Outcome: v.outcome, Ended: time.Now().UTC()}
		for i := 0; i < v.total; i++ {
			r.Trials = append(r.Trials, Trial{Number: i + 1, Outcome: v.outcome, Diverged: i < v.diverged})
		}
		if e = db.Put("experiment", r.ID, r); e != nil {
			t.Fatal(e)
		}
	}
	r, e := m.Run(Config{Method: 12, Profile: "permissive"})
	if e != nil || r.SelectedStrategy != 2 {
		t.Fatalf("selection %+v: %v", r, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, e = m.RunContext(ctx, Config{Method: 3, Trials: 100})
	if e != nil || r.Outcome != "CANCELLED" || len(r.Trials) != 0 {
		t.Fatalf("cancelled run %+v %v", r, e)
	}
	var c Config
	json.Unmarshal([]byte(`{"Method":3,"Trials":0}`), &c)
	if _, e = m.Run(c); e == nil {
		t.Fatal("zero trials accepted")
	}
	m.Close()
	if _, e = m.Run(Config{Method: 3}); e == nil {
		t.Fatal("closed manager accepted run")
	}
}

func TestAdaptiveSelectionReadsRecentHistoryBeyondListPage(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	now := time.Now().UTC()
	eligible := Result{
		ID: "eligible", Method: 3, Profile: "permissive", Execution: "SIMULATED",
		Outcome: "SIMULATED_DIVERGENCE", Ended: now,
		Config: defaults(Config{Method: 3, Profile: "permissive", Trials: 1}),
		Trials: []Trial{{Number: 1, Outcome: "SIMULATED_DIVERGENCE", Diverged: true}},
	}
	if err = db.Put("experiment", eligible.ID, eligible); err != nil {
		t.Fatal(err)
	}
	noise := make([]storage.Record, 1000)
	for i := range noise {
		noise[i] = storage.Record{Kind: "experiment", ID: fmt.Sprintf("noise-%04d", i), Body: map[string]any{"Ended": now, "Outcome": "CANCELLED"}}
	}
	if err = db.PutBatch(noise); err != nil {
		t.Fatal(err)
	}
	if rows, err := db.List("experiment"); err != nil || len(rows) != 1000 {
		t.Fatalf("expected bounded UI history page, got %d: %v", len(rows), err)
	}
	result, err := m.Run(Config{Method: 12, Profile: "permissive"})
	if err != nil || result.SelectedStrategy != 3 {
		t.Fatalf("recent strategy hidden beyond first history page: %+v, %v", result, err)
	}
}

func TestAdaptiveSelectionRejectsInconsistentStoredTrials(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	invalid := Result{
		ID: "inconsistent", Method: 3, Profile: "permissive", Execution: "SIMULATED",
		Outcome: "SIMULATED_DIVERGENCE", Ended: time.Now().UTC(),
		Config: defaults(Config{Method: 3, Profile: "permissive", Trials: 1}),
		Trials: []Trial{{Number: 1, Outcome: "SIMULATED_DIVERGENCE", Diverged: false}},
	}
	if err = db.Put("experiment", invalid.ID, invalid); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Run(Config{Method: 12, Profile: "permissive"}); err == nil {
		t.Fatal("inconsistent divergence history was accepted")
	}
}
