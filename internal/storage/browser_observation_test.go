package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRecentBrowserObservationsOnlyVerifiedHistory(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	now := time.Now().UTC().Truncate(time.Second)
	since := now.Add(-time.Hour)
	type row map[string]any
	samples := []func(row){
		func(r row) { r["Method"] = 13 },
		func(r row) { r["Ended"] = since },
		func(r row) { r["Method"] = 37 },
		func(r row) { r["Execution"] = "SIMULATED" },
		func(r row) { r["Config"] = row{} },
		func(r row) { r["Live"].(row)["Status"] = "FAILED" },
		func(r row) { r["Live"].(row)["Outcome"] = row{"Validated": "NOT_VALIDATED"} },
		func(r row) { r["MethodObservations"].(row)["PathKey"] = "other" },
		func(r row) { r["MethodObservations"].(row)["Current"] = nil },
		func(r row) { r["Ended"] = since.Add(-time.Second) },
		func(r row) { r["Ended"] = now },
		func(r row) { r["Ended"] = now.Add(time.Hour) },
	}
	for i, change := range samples {
		record := row{"Method": 12, "Ended": now.Add(-time.Minute), "Execution": "LIVE_PASSIVE", "Config": row{"Browser": row{"ObservationOnly": true}}, "Live": row{"Status": "COMPLETED", "Outcome": row{"Validated": "UNCHANGED_TRAFFIC_OBSERVED"}}, "MethodObservations": row{"PathKey": "key", "Current": row{"Connections": i + 1}}}
		change(record)
		if err := store.Put("experiment", fmt.Sprint(i), record); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := store.RecentBrowserObservations(context.Background(), "key", since, now)
	if err != nil || len(rows) != 2 {
		t.Fatalf("wrong result: %s %v", rows, err)
	}
	total := 0
	for _, r := range rows {
		var c struct{ Connections int }
		if json.Unmarshal(r, &c) != nil {
			t.Fatal("invalid observation summary")
		}
		total += c.Connections
	}
	if total != 3 {
		t.Fatalf("included the wrong sessions: %s", rows)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.RecentBrowserObservations(ctx, "key", since, now); !errors.Is(err, context.Canceled) {
		t.Fatalf("did not cancel history query: %v", err)
	}
}
