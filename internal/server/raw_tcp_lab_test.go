package server

import (
	"context"
	"encoding/json"
	"fmt"
	"medodpi/internal/experiment"
	"os"
	"path/filepath"
	"testing"
)

// Each operation uses only its disposable loopback sockets, capture filter and
// raw sender. No interception, firewall, routing or external endpoints are used.
func TestRawTCPOwnedLoopbackLaboratory(t *testing.T) {
	if os.Getenv("MEDODPI_RAW_TCP_LAB") != "1" {
		t.Skip("requires explicit local raw socket/capture laboratory")
	}
	for _, id := range []int{1, 2, 3, 4, 5, 6, 9, 10, 20, 21, 22, 47, 54} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			root, err := os.MkdirTemp("", "medodpi-raw-tcp-")
			if err != nil {
				t.Fatal(err)
			}
			s, err := New(root)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			c := experiment.Config{Method: id, Trials: 1, Execution: "live", Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "lo", LiveTarget: "127.0.0.1", TimeoutMS: 15000}
			r, err := s.runExperiment(context.Background(), c)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.MarshalIndent(r, "", "  ")
			_ = os.WriteFile(filepath.Join(root, "report.json"), data, 0600)
			t.Log("Evidence:", filepath.Join(root, "report.json"))
			if r.Live == nil || r.Live.Status != "COMPLETED" || r.Live.Outcome.Validated != "METHOD_OPERATION_OBSERVED" {
				t.Fatalf("wire workflow incomplete: %s", data)
			}
			if len(r.Live.Captures) != 2 || r.Live.CapturePackets == 0 {
				t.Fatal("no actual original/result packets")
			}
		})
	}
}
