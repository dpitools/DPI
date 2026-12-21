package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"medodpi/internal/experiment"
	"medodpi/internal/laboratory"
)

// This suite must run in the verified owned client namespace. A skipped suite
// is not a laboratory pass and must never promote catalogue evidence levels.
func TestLiveEngineOwnedNamespaceLaboratory(t *testing.T) {
	if os.Getenv("MEDODPI_LIVE_ENGINE_LAB") != "1" {
		t.Skip("requires lab/run-live-engine.sh in the owned Linux laboratory")
	}
	if err := laboratory.VerifyAgentRole("client"); err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("MEDODPI_LIVE_RESULTS")
	if !filepath.IsAbs(output) {
		t.Fatal("MEDODPI_LIVE_RESULTS must name an absolute evidence directory")
	}
	for _, method := range experiment.Methods() {
		for variant := range method.Variants {
			config := experiment.Config{Method: method.ID, Variant: variant, Trials: 1, Execution: "live", Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "lo", LiveTarget: "127.0.0.1", TimeoutMS: 15000}
			if len(experiment.LiveRequirements(config)) > 0 {
				continue
			}
			t.Run(fmt.Sprintf("method-%02d/variant-%02d", method.ID, variant), func(t *testing.T) {
				root := filepath.Join(output, fmt.Sprintf("method-%02d-variant-%02d", method.ID, variant))
				s, err := New(root)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				result, err := s.runExperiment(context.Background(), config)
				if err != nil {
					t.Fatal(err)
				}
				data, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "live-report.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
				if result.Live == nil || result.Live.Status != "COMPLETED" {
					t.Fatalf("workflow did not complete: %s", data)
				}
				if len(result.Live.Captures) != 2 || len(result.Live.Plans) != 1 || !result.Live.Plans[0].Validated {
					t.Fatalf("mandatory pipeline evidence incomplete: %s", data)
				}
				for _, capture := range result.Live.Captures {
					file, ok := s.Capture.File(capture.FileID)
					if !ok || file.Size <= 24 || capture.Packets == 0 {
						t.Fatalf("actual %s capture missing", capture.Phase)
					}
				}
				if result.Live.Outcome.Validated != "METHOD_OPERATION_OBSERVED" {
					t.Fatalf("wire evidence did not establish selected operation: %s", data)
				}
				if result.Live.Outcome.ProtocolDesynchronization != "NOT_MEASURED" {
					t.Fatal("unmeasured middlebox behavior reported as demonstrated")
				}
				raw, err := s.Store.Get("experiment", result.ID)
				if err != nil {
					t.Fatal(err)
				}
				var persisted experiment.Result
				if json.Unmarshal(raw, &persisted) != nil || persisted.Live == nil || persisted.Live.Status != result.Live.Status {
					t.Fatal("stored report does not match live outcome")
				}
			})
		}
	}
}
