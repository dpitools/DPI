package storage

import (
	"testing"
)

func TestAdditiveResearchMigrationPreservesHistory(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Put("experiment", "legacy", map[string]any{"ID": "legacy", "Trials": []map[string]any{{"Number": 1}}, "Artifacts": []map[string]any{{"ID": "a1"}}}); e != nil {
		t.Fatal(e)
	}
	s.DB.Close()
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.DB.Close()
	if _, e = s.Get("experiment", "legacy"); e != nil {
		t.Fatal("migration lost history", e)
	}
	for _, view := range []string{"experiment_runs", "trial_records", "captured_artifacts"} {
		var n int
		if e = s.DB.QueryRow("SELECT count(*) FROM " + view).Scan(&n); e != nil || n != 1 {
			t.Fatalf("%s: %d %v", view, n, e)
		}
	}
	if e = s.Migrate(); e != nil {
		t.Fatal("migration not idempotent", e)
	}
}
