package experiment

import "testing"

func TestCapabilityMatrixCoversEveryMethodVariantAndStatesEvidenceBoundary(t *testing.T) {
	rows := CapabilityMatrix()
	methods := Methods()
	if len(rows) != MethodCount || len(methods) != MethodCount {
		t.Fatalf("capability rows=%d registry=%d", len(rows), len(methods))
	}
	for i, row := range rows {
		method := methods[i]
		if row.ID != method.ID || row.Name != method.Name || len(row.Variants) != len(method.Variants) {
			t.Fatalf("capability row %d drifted from registry: %+v", i, row)
		}
		if len(row.Modes) != 5 || row.EvidenceBoundary == "" {
			t.Fatalf("method %d lacks mode/evidence coverage", row.ID)
		}
		available := false
		for _, mode := range row.Modes {
			if len(mode.VariantRequirements) != len(row.Variants) || mode.EvidenceBoundary == "" {
				t.Fatalf("method %d mode %s does not cover all variants", row.ID, mode.Mode)
			}
			for _, variant := range mode.VariantRequirements {
				if variant.Available {
					available = true
					if len(variant.Missing) != 0 {
						t.Fatalf("method %d variant %d is available with missing requirements", row.ID, variant.Variant)
					}
				} else if len(variant.Missing) == 0 {
					t.Fatalf("method %d variant %d is unavailable without a reason", row.ID, variant.Variant)
				}
			}
		}
		if !available {
			t.Fatalf("method %d has no runnable registered mode", row.ID)
		}
	}
}

func TestCapabilityMatrixDistinguishesOfflineModelEndpointAndBrowserSupport(t *testing.T) {
	byID := map[int]MethodCapability{}
	for _, row := range CapabilityMatrix() {
		byID[row.ID] = row
	}
	mode := func(id int, name string) ModeCapability {
		for _, candidate := range byID[id].Modes {
			if candidate.Mode == name {
				return candidate
			}
		}
		t.Fatalf("method %d missing mode %s", id, name)
		return ModeCapability{}
	}
	if !mode(6, "simulation").Available || !mode(6, "browser-live").Available {
		t.Fatal("TCP overlap model and browser packet adapter were not reported")
	}
	if !mode(24, "local-endpoint").Available || !mode(24, "live").Available {
		t.Fatal("HTTP local endpoint adapters were not reported")
	}
	if mode(13, "live").Available || mode(13, "browser-live").Available {
		t.Fatal("server-role experiment was exposed without its response-path adapter")
	}
	if !mode(1, "browser-live").Available || !mode(37, "browser-live").Available {
		t.Fatal("registered browser method adapters were hidden")
	}
	for _, id := range []int{6, 8, 9, 10, 11, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 35, 36, 47, 48, 49, 55, 56, 57, 40, 51, 52, 53, 24, 25, 26, 27, 28, 54, 31, 32, 33, 34, 45, 46, 50} {
		if !mode(id, "browser-live").Available {
			t.Errorf("registered browser adapter %d hidden", id)
		}
	}
	for _, id := range []int{29, 30, 43, 44} {
		if mode(id, "browser-live").Available {
			t.Errorf("DNS method %d unexpectedly gained browser support", id)
		}
	}
	if mode(42, "offline").Available || !mode(42, "local-endpoint").Available {
		t.Fatal("QUIC path migration mode requirements were flattened")
	}
}
