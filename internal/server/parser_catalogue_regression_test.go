package server

import (
	"context"
	"strings"
	"testing"

	"medodpi/internal/experiment"
)

func TestTCPResearchProfilesAreDiscoverableAndExecutable(t *testing.T) {
	for _, protocol := range []string{"TCP-URG", "TCP-SYN-DATA", "TCP-MSS"} {
		found := 0
		for _, p := range parserProfiles() {
			if !strings.HasPrefix(p.ID, protocol+".") {
				continue
			}
			found++
			profile := strings.TrimPrefix(p.ID, protocol+".")
			if err := experiment.ValidateProfiles(protocol, []string{profile}); err != nil {
				t.Fatalf("advertised profile is unusable: %s: %v", p.ID, err)
			}
			r, err := experiment.AnalyzeProtocol(context.Background(), protocol, nil, []string{profile}, "tcp")
			if err != nil || len(r.Results) != 1 || r.Results[0].Profile != profile {
				t.Fatalf("profile does not reach its engine: %s: %v", p.ID, err)
			}
		}
		if found != 2 {
			t.Fatalf("%s: expected two discoverable profiles, got %d", protocol, found)
		}
	}
}
