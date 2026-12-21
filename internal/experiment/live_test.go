package experiment

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

func approvedTestPlan(t *testing.T) LiveMethodPlan {
	t.Helper()
	p, err := BuildLivePlan(Config{Method: 39, Execution: "live"})
	if err != nil {
		t.Fatal(err)
	}
	p.Target = "127.0.0.1:12345"
	p.Transport = "tcp"
	p.BaselineAccepted = true
	p.BaselinePackets = 8
	client, server := uint32(100), uint32(200)
	p.InitialConnectionState = []*flow.Flow{{Handshake: true, Server: "[127.0.0.1]:12345", Transport: "TCP", Directions: [2]flow.Direction{{Initial: &client}, {Initial: &server}}}}
	return p
}
func TestLiveIndependentValidatorRejectsMissingEvidenceAndTampering(t *testing.T) {
	if err := ValidateLivePlan(approvedTestPlan(t)); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*LiveMethodPlan){
		"no packets":        func(p *LiveMethodPlan) { p.BaselinePackets = 0 },
		"no state":          func(p *LiveMethodPlan) { p.InitialConnectionState = nil },
		"failed control":    func(p *LiveMethodPlan) { p.BaselineAccepted = false },
		"wrong identity":    func(p *LiveMethodPlan) { p.MethodName = "another method" },
		"wrong operation":   func(p *LiveMethodPlan) { p.Operation = "send arbitrary packet" },
		"wrong variant":     func(p *LiveMethodPlan) { p.Variant = 99 },
		"public target":     func(p *LiveMethodPlan) { p.Target = "192.0.2.1:443" },
		"hostname":          func(p *LiveMethodPlan) { p.Target = "localhost:443" },
		"zero port":         func(p *LiveMethodPlan) { p.Target = "127.0.0.1:0" },
		"unbounded packets": func(p *LiveMethodPlan) { p.PacketLimit = 999999 },
		"unbounded time":    func(p *LiveMethodPlan) { p.TimeoutMS = 999999 },
	} {
		t.Run(name, func(t *testing.T) {
			p := approvedTestPlan(t)
			change(&p)
			if ValidateLivePlan(p) == nil {
				t.Fatal("unsafe/incomplete plan accepted")
			}
		})
	}
}
func TestLiveRequirementsNeverTreatReplayAsWireAdapter(t *testing.T) {
	for _, id := range []int{13, 23, 35, 36, 48, 49, 50} {
		if len(LiveRequirements(Config{Method: id})) == 0 {
			t.Fatalf("method %d lacks a wire adapter", id)
		}
	}
	for _, id := range []int{1, 2, 3, 4, 5, 6, 9, 10, 20, 21, 22, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 51, 52, 53, 54, 55, 56, 57} {
		if missing := LiveRequirements(Config{Method: id}); len(missing) > 0 {
			t.Fatalf("method %d: %v", id, missing)
		}
	}
	for _, c := range []Config{{Method: 38, Variant: 6}, {Method: 55, Variant: 8}, {Method: 56, Variant: 4}, {Method: 57, Variant: 1}} {
		if len(LiveRequirements(c)) == 0 {
			t.Fatal("unimplemented variant passed", c)
		}
	}
}
func TestLiveConfigCannotInstallLifecycleFromJSON(t *testing.T) {
	var c Config
	if json.Unmarshal([]byte(`{"Method":24,"Lifecycle":{}}`), &c) == nil {
		t.Fatal("untrusted lifecycle accepted")
	}
	if _, err := NewManager(t.TempDir(), nil).RunContext(context.Background(), Config{Method: 24, Execution: "live", Confirmed: true}); err == nil || !strings.Contains(err.Error(), "capture lifecycle") {
		t.Fatal("direct manager bypassed capture", err)
	}
}
func TestLiveObservationDoesNotPromoteApplicationSuccess(t *testing.T) {
	endpoint := &EndpointObservation{ApplicationSucceeded: true, Outcome: "APPLICATION_REQUEST_SUCCEEDED", WireInput: []byte("expected")}
	for _, id := range []int{24, 37, 55, 56, 57} {
		a := ValidateLiveObservation(Config{Method: id, Variant: 2}, LivePacketAnalysis{Packets: 100}, endpoint)
		if a.OperationObserved {
			t.Fatalf("method %d trusted HTTP/application success or packet count", id)
		}
	}
	a := ValidateLiveObservation(Config{Method: 24}, LivePacketAnalysis{ClientPayloads: []LivePayload{{Bytes: []byte("different")}}}, endpoint)
	if a.OperationObserved {
		t.Fatal("wrong bytes counted as executed method")
	}
	endpoint.ApplicationSucceeded = false
	endpoint.Outcome = "ENDPOINT_REJECTED"
	a = ValidateLiveObservation(Config{Method: 24}, LivePacketAnalysis{ClientPayloads: []LivePayload{{Bytes: []byte("expected")}}}, endpoint)
	if !a.OperationObserved {
		t.Fatal("wire operation observation incorrectly depends on endpoint acceptance")
	}
	fastOpen := ValidateLiveObservation(Config{Method: 56, Variant: 3}, LivePacketAnalysis{TCPHandshakes: 1}, endpoint)
	if fastOpen.OperationObserved {
		t.Fatal("Fast Open syscall/ordinary handshake proves no SYN-data")
	}
}
func TestLivePacketAnalyzerUsesActualTCPFlags(t *testing.T) {
	packets := []*packet.Packet{{Source: "127.0.0.1", SrcPort: 1000, Flags: "S", PayloadLength: 4}, {Source: "127.0.0.1", SrcPort: 1000, Flags: "AU", UrgentPointer: 1}, {Source: "127.0.0.1", SrcPort: 2000, Flags: "R"}}
	flows := []*flow.Flow{{Client: "[127.0.0.1]:1000", Transport: "TCP", Handshake: true}}
	a := AnalyzeLivePackets(Config{Method: 56}, packets, flows)
	if a.SYNDataPackets != 1 || a.UrgentPackets != 1 || a.Resets != 1 || a.TCPHandshakes != 1 {
		t.Fatalf("capture facts lost: %+v", a)
	}
}
