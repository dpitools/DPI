//go:build linux

package method01

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"medodpi/internal/capture"
)

// Opt-in test of the actual client against a disposable test fixture. It is
// not a destination server product and makes no Internet/DPI claim.
func TestLiveProfilesOnOwnedFixture(t *testing.T) {
	ip := os.Getenv("MEDODPI_METHOD01_TEST_IP")
	iface := os.Getenv("MEDODPI_METHOD01_TEST_INTERFACE")
	if ip == "" || iface == "" {
		t.Skip("requires explicitly configured disposable network fixture")
	}
	mode := os.Getenv("MEDODPI_METHOD01_TEST_MODE")
	if mode == "" {
		mode = "DIRECT"
	}
	physical := os.Getenv("MEDODPI_METHOD01_TEST_PHYSICAL")
	if physical == "" {
		physical = iface
	}
	settings := Settings{Enabled: true, Targets: []Target{{Name: "fixture", IP: ip, Port: 18080, Interfaces: []string{iface}, PhysicalInterface: physical, Modes: []string{mode}, VPNPeerIP: os.Getenv("MEDODPI_METHOD01_TEST_VPN_PEER"), VPNPeerPort: 51820, VPNTransport: "udp"}}}
	for _, profile := range []string{"A", "B", "C"} {
		t.Run(profile, func(t *testing.T) {
			root := t.TempDir()
			if base := os.Getenv("MEDODPI_METHOD01_TEST_RESULTS"); base != "" {
				root = filepath.Join(base, profile)
				if e := os.MkdirAll(root, 0700); e != nil {
					t.Fatal(e)
				}
			}
			m := capture.New(root)
			defer m.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			r, e := RunLive(ctx, capture.ID(), settings, LiveRequest{TargetName: "fixture", Profile: profile, Interface: iface, Mode: mode, Payload: "MEDODPI_TEST_PAYLOAD", Activated: true}, m)
			if e != nil {
				t.Fatal(e)
			}
			b, _ := json.MarshalIndent(r, "", "  ")
			if e = os.WriteFile(filepath.Join(root, "report.json"), b, 0600); e != nil {
				t.Fatal(e)
			}
			t.Logf("Profile %s report: %s", profile, filepath.Join(root, "report.json"))
			if !r.Connected || r.Status != "CLIENT_OPERATION_OBSERVED" || len(r.Captures) != map[string]int{"DIRECT": 2, "VPN": 4}[mode] || r.DPIConclusion != "UNVERIFIED" || r.ApplicationDelivered != "UNVERIFIED" {
				t.Fatalf("live client operation failed: %s", b)
			}
			if profile != "A" && (!r.ProbeTransmitted || !r.ProbeCaptured || !r.Construction.Validated || !r.Transmission.SocketReturnedSuccess) {
				t.Fatalf("no independently captured probe: %s", b)
			}
			if profile != "B" && (!r.LegitimateTransmitted || !r.LegitimateCaptured || r.ResponseSHA256 != Hash([]byte("MEDODPI_TEST_PAYLOAD"))) {
				t.Fatalf("legitimate response missing: %s", b)
			}
			for _, c := range r.Captures {
				if c.Error != "" || c.SHA256 == "" || (c.Interface != iface && c.Interface != physical) || c.Direction == "" {
					t.Fatal(fmt.Sprintf("bad capture %+v", c))
				}
			}
		})
	}
}
