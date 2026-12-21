package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"medodpi/internal/storage"
)

func TestCancellationWhileWaitingForStorageCannotPersistSuccess(t *testing.T) {
	for _, id := range []int{3, 24, 42} {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			testCancellationWhileWaitingForStorage(t, id)
		})
	}
}

func testCancellationWhileWaitingForStorage(t *testing.T, method int) {
	root := t.TempDir()
	db, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(root, db)
	defer m.Close()
	// Hold the sole DB connection. The real experiment can parse, finish its
	// trial and write artifacts, but cannot commit a terminal result yet.
	connection, err := db.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type response struct {
		result *Result
		err    error
	}
	finished := make(chan response, 1)
	go func() {
		c := Config{Method: method, Trials: 1}
		if method == 42 {
			c.Execution, c.Confirmed = "local-endpoint", true
		}
		r, err := m.RunContext(ctx, c)
		finished <- response{r, err}
	}()
	deadline := time.After(5 * time.Second)
	for !strings.HasPrefix(m.Status()["Stage"].(string), "storage/") {
		select {
		case early := <-finished:
			t.Fatalf("run ended before storage checkpoint: %v", early.err)
		case <-deadline:
			t.Fatal("experiment never reached storage checkpoint")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	connection.Close()
	select {
	case got := <-finished:
		if got.err != nil {
			t.Fatal(got.err)
		}
		r := got.result
		if r.Outcome != "CANCELLED" || r.Classification != "CANCELLED" || r.Assessment.Outcome != "CANCELLED" || len(r.Trials) != 1 {
			t.Fatalf("late cancellation persisted as success: outcome=%s classification=%s assessment=%s trials=%d", r.Outcome, r.Classification, r.Assessment.Outcome, len(r.Trials))
		}
		raw, err := db.Get("experiment", r.ID)
		if err != nil {
			t.Fatal(err)
		}
		var restored Result
		if err = json.Unmarshal(raw, &restored); err != nil || restored.Outcome != "CANCELLED" || restored.Assessment.Outcome != "CANCELLED" {
			t.Fatalf("cancelled result disagrees with stored history: %s: %v", raw, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled run did not finalize")
	}
}
