package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"testing"
)

func TestEveryExpandedEntryHasIndependentOfflineResult(t *testing.T) {
	dir := t.TempDir()
	db, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for id := 24; id <= 41; id++ {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			r, e := m.Run(Config{Method: id, Trials: 1, Execution: "offline"})
			if e != nil {
				t.Fatal(e)
			}
			if r.Method != id || r.Execution != "OFFLINE_ANALYSIS" || r.Comparison == nil || len(r.Artifacts) < 5 || len(r.Trials) != 1 || r.Endpoint != nil {
				t.Fatalf("incomplete/overclaimed result %+v", r)
			}
			for _, a := range r.Artifacts {
				b, e := os.ReadFile(filepath.Join(dir, "experiments", fmt.Sprintf("method%02d", id), r.ID, a.Name))
				if e != nil {
					t.Fatal(e)
				}
				hash := sha256.Sum256(b)
				if a.SHA256 != hex.EncodeToString(hash[:]) {
					t.Fatal("artifact hash mismatch")
				}
			}
			if _, e = db.Get("experiment", r.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = db.Get("parser_comparison", r.ID); e != nil {
				t.Fatal(e)
			}
		})
	}
	if _, e = m.Run(Config{Method: 42, Trials: 1, Execution: "offline"}); e == nil {
		t.Fatal("migration simulated without real transport")
	}
}
func TestDisposableLocalEndpointObservationsAreRealAndSeparate(t *testing.T) {
	dir := t.TempDir()
	db, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for _, id := range []int{24, 25, 26, 28, 37, 38, 39, 40} {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			r, e := m.RunContext(context.Background(), Config{Method: id, Trials: 1, Execution: "local-endpoint", Confirmed: true})
			if e != nil {
				t.Fatal(e)
			}
			if r.BaselineEndpoint == nil || r.Endpoint == nil || !r.BaselineEndpoint.ApplicationSucceeded {
				t.Fatalf("baseline failed %+v", r.BaselineEndpoint)
			}
			if r.Endpoint.Implementation == "" || r.Endpoint.DurationMS < 0 || r.Environment != "DISPOSABLE_LOOPBACK_ENDPOINT" {
				t.Fatalf("endpoint observation missing: env=%s endpoint=%+v", r.Environment, r.Endpoint)
			}
			if id >= 37 && (!r.Endpoint.HandshakeComplete || !r.Endpoint.ApplicationSucceeded || r.Endpoint.ResponseSHA256 != r.Endpoint.ExpectedResponseSHA256) {
				t.Fatalf("TLS endpoint test failed: %+v", r.Endpoint)
			}
		})
	}
	if _, e = m.Run(Config{Method: 37, Trials: 1, Execution: "local-endpoint"}); e == nil {
		t.Fatal("active loopback request did not require confirmation")
	}
}
