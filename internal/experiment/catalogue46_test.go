package experiment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCatalogue46RejectsMissingDuplicateAndMalformedEntries(t *testing.T) {
	base, _ := source.ReadFile("registry.json")
	advanced, _ := source.ReadFile("advanced_registry.json")
	if entries, err := LoadCatalogue(base, advanced); err != nil || len(entries) != MethodCount {
		t.Fatalf("catalogue: %d %v", len(entries), err)
	}
	for _, parts := range [][][]byte{{base}, {base, advanced, base}, {base, []byte(`[{"ID":47}]`)}, {[]byte("{"), advanced}} {
		if _, err := LoadCatalogue(parts...); err == nil {
			t.Fatal("invalid catalogue accepted")
		}
	}
	for _, method := range Methods() {
		if method.StableID != fmt.Sprintf("method-%02d", method.ID) || method.ExecutionHandler == "" || method.ImplementationStatus == "" {
			t.Fatalf("missing mapping: %+v", method)
		}
		wantLiveStatus := "OFFLINE_ONLY"
		switch {
		case method.ID == 1 && !rawTCPMethod(method.ID):
			wantLiveStatus = "CONTROLLED_LAB_CLI_ONLY_UNVERIFIED"
		case liveOperation(method.ID) != "":
			wantLiveStatus = "LIVE_CAPTURE_ADAPTER_LAB_UNVERIFIED"
		case slices.Contains(method.TestModes, "local-endpoint"):
			wantLiveStatus = "LOCAL_REPLAY_ONLY"
		case slices.Contains(method.TestModes, "simulation"):
			wantLiveStatus = "SIMULATION_ONLY"
		}
		if method.LiveStatus != wantLiveStatus {
			t.Fatalf("method %d live status = %q, want %q", method.ID, method.LiveStatus, wantLiveStatus)
		}
	}
	methods := Methods()
	methods[0].Source[0] = "mutated"
	if Methods()[0].Source[0] == "mutated" {
		t.Fatal("caller can mutate catalogue")
	}
}

func TestMethods43Through46ExecutePersistAndKeepIndependentInputs(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	hashes := map[string]bool{}
	for id := 43; id <= 46; id++ {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			method, _ := MethodByID(id)
			for variant := range method.Variants {
				r, err := m.Run(Config{Method: id, Variant: variant, Trials: 2, Execution: "offline"})
				if err != nil {
					t.Fatal(err)
				}
				if r.Method != id || len(r.Trials) != 2 || r.Endpoint != nil || r.Assessment.EndpointMeasured || r.Assessment.Level != "PARSER" || len(r.Artifacts) < 5 {
					t.Fatalf("invalid result: %+v", r)
				}
				comparison := r.Comparison.(differential.Report)
				if variant == 0 {
					if hashes[comparison.ArtifactSHA256] {
						t.Fatal("different methods reused the same candidate")
					}
					hashes[comparison.ArtifactSHA256] = true
				}
				for _, artifact := range r.Artifacts {
					b, err := os.ReadFile(filepath.Join(dir, "experiments", fmt.Sprintf("method%02d", id), r.ID, artifact.Name))
					if err != nil || artifact.SHA256 != hashBytes(b) {
						t.Fatalf("artifact: %v", err)
					}
				}
				if _, err := db.Get("parser_comparison", r.ID); err != nil {
					t.Fatal(err)
				}
				stored, err := db.Get("experiment", r.ID)
				if err != nil {
					t.Fatal(err)
				}
				var restored Result
				if err := json.Unmarshal(stored, &restored); err != nil || restored.Method != id || restored.Config.Variant != variant {
					t.Fatalf("persistence: %v", err)
				}
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.RunContext(ctx, Config{Method: 46, Trials: 1}); err == nil {
		t.Fatal("pre-cancelled advanced run accepted")
	}
}

func TestMethodSpecificValidationMatchesManager(t *testing.T) {
	for _, c := range []Config{{Method: 43, Variant: 8}, {Method: 44, Variant: 10}, {Method: 45, Variant: 8}, {Method: 46, Transport: "tcp"}, {Method: 31, ParserProfiles: []string{"DNS.strict"}}, {Method: 43, Execution: "local-endpoint"}, {Method: 37, Execution: "local-endpoint", Confirmed: true, Input: "not generated TLS"}} {
		if _, err := Validate(c); err == nil {
			t.Fatalf("invalid configuration accepted: %+v", c)
		}
	}
	if _, err := Validate(Config{Method: 31, ParserProfiles: []string{"strict", "last-arrival"}}); err != nil {
		t.Fatal("valid QUIC profiles rejected", err)
	}
	for _, mode := range []string{"offline", "simulation", "lab"} {
		if CheckCompatibility(42, mode).Available {
			t.Fatalf("migration incorrectly available in %s", mode)
		}
	}
}

func TestMethods43And44RealResolverResponsesAndSavedWireArtifacts(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for _, transport := range []string{"udp", "tcp"} {
		for _, id := range []int{43, 44} {
			for _, variant := range []int{0, 1, 3, 4, 5, 6} {
				if id == 43 && variant == 6 {
					continue
				}
				c := Config{Method: id, Variant: variant, Trials: 1, Execution: "local-endpoint", Confirmed: true, Transport: transport}
				r, err := m.Run(c)
				if err != nil {
					t.Fatal(err)
				}
				if r.BaselineEndpoint == nil || !r.BaselineEndpoint.ApplicationSucceeded || r.Endpoint == nil || !r.Assessment.EndpointMeasured {
					t.Fatalf("missing endpoint observations: %+v", r)
				}
				if variant == 1 && (!r.Endpoint.ApplicationSucceeded || r.Assessment.Outcome != "PASS") {
					t.Fatalf("control failed: %+v", r.Endpoint)
				}
				if id == 44 && variant != 1 && (r.Endpoint.ApplicationSucceeded || r.Assessment.Outcome != "FAIL") {
					t.Fatalf("multi-question unsupported resolver overclaimed: %+v", r.Endpoint)
				}
				path := filepath.Join(dir, "experiments", fmt.Sprintf("method%02d", id), r.ID, "trial-001-candidate-response.bin")
				wire, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(wire, r.Endpoint.WireResponse) {
					t.Fatalf("response not preserved: %v", err)
				}
				t.Logf("method=%d variant=%d transport=%s outcome=%s host=%s", id, variant, transport, r.Endpoint.Outcome, r.Endpoint.Host)
			}
		}
	}
}

func TestAssessmentNeverTurnsTimeoutIntoEndpointRejectionOrFieldSuccess(t *testing.T) {
	parser := differential.Compare(nil)
	a := assessAdvanced(parser, parser, &EndpointObservation{ApplicationSucceeded: true}, &EndpointObservation{Error: "i/o timeout"}, false)
	if a.Outcome != "INCONCLUSIVE" || a.ApplicationSucceeded || !strings.Contains(a.Detail, "timeout") {
		t.Fatalf("timeout misclassified: %+v", a)
	}
	if a := assessAdvanced(parser, parser, nil, nil, true); a.Outcome != "CANCELLED" {
		t.Fatal("cancellation lost")
	}
}
