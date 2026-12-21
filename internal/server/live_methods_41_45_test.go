//go:build linux

package server

import (
	"context"
	"fmt"
	"testing"

	"medodpi/internal/experiment"
)

func TestMethods41To45OfflineAndLocalEndpoint(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	caps := browserCapabilities()
	methods := caps["Methods"].([]map[string]any)
	for _, row := range methods {
		id := row["ID"].(int)
		if id >= 41 && id <= 45 {
			t.Logf("Method %d: BrowserVariants=%v BrowserTransport=%v ManualCompatible=%v",
				id, row["BrowserVariants"], row["BrowserTransport"], row["ManualCompatible"])
		}
	}

	for _, m := range experiment.Methods() {
		if m.ID < 41 || m.ID > 45 {
			continue
		}
		for v, vname := range m.Variants {
			for _, mode := range m.TestModes {
				if mode != "offline" && mode != "local-endpoint" {
					continue
				}
				name := fmt.Sprintf("M%02d_V%d_%s", m.ID, v, mode)
				t.Run(name, func(t *testing.T) {
					cfg := experiment.Config{
						Method:    m.ID,
						Variant:   v,
						Trials:    1,
						TimeoutMS: 5000,
						Execution: mode,
						Confirmed: true,
					}
					res, err := s.runExperiment(context.Background(), cfg)
					if err != nil {
						t.Fatalf("M%02d V%d (%s) [%s] error: %v", m.ID, v, vname, mode, err)
					}
					if res.Outcome == "FAILED" {
						t.Errorf("M%02d V%d (%s) [%s] outcome=FAILED", m.ID, v, vname, mode)
					}
					t.Logf("M%02d V%d (%s) [%s]: outcome=%s", m.ID, v, vname, mode, res.Outcome)
				})
			}
		}
	}
}
