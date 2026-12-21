package server

import (
	"context"
	"errors"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserObservationCountsByDirection(t *testing.T) {
	f := &flow.Flow{ID: "owned", Client: "[127.0.0.1]:1111", Server: "[127.0.0.1]:2222", Handshake: true}
	segment := func(port uint16, flags string) *packet.Packet {
		return &packet.Packet{FlowID: f.ID, Source: "127.0.0.1", SrcPort: port, HeaderLength: 20, Flags: flags}
	}
	var counts browserCounts
	observeBrowserFlow(&counts, f, []*packet.Packet{segment(1111, "S"), segment(1111, "S"), {FlowID: "other", HeaderLength: 20, Flags: "R"}, segment(2222, "SA"), segment(2222, "RA"), segment(1111, "R"), {FlowID: f.ID, Flags: "R"}})
	if counts != (browserCounts{Handshakes: 1, ClientSYN: 2, SYNACK: 1, InboundResets: 1, OutboundResets: 1}) {
		t.Fatal(counts)
	}
	counts = browserCounts{}
	observeBrowserFlow(&counts, f, []*packet.Packet{segment(1111, "S"), segment(2222, "S"), segment(2222, "S"), segment(2222, "SA")})
	if counts.BothOpened != 1 || counts.PeerSYN != 2 {
		t.Fatal(counts)
	}
	counts = browserCounts{}
	observeBrowserFlow(&counts, f, []*packet.Packet{segment(1111, "S"), segment(2222, "SA"), segment(2222, "S")})
	if counts.BothOpened != 0 {
		t.Fatal("ordinary handshake misclassified")
	}
}

func TestObservationRejectsOtherAuthoritiesAndMixedPaths(t *testing.T) {
	for _, id := range []int{12, 13} {
		b := browserRun{c: experiment.Config{Method: id, Browser: &experiment.BrowserConfig{Browser: "manual", ObservationOnly: true, URL: "https://owned.test:8443/"}}}
		for _, authority := range []string{"other.test:8443", "owned.test:443"} {
			req := httptest.NewRequest("CONNECT", "https://"+authority, nil)
			req.Host = authority
			resp := httptest.NewRecorder()
			b.handleCONNECT(resp, req)
			if resp.Code != http.StatusForbidden || b.methodStarted {
				t.Fatalf("unauthorized authority reached observation: %s", authority)
			}
		}
		if _, err := b.browserObservation(context.Background()); err == nil {
			t.Error("empty observation accepted")
		}
		b.path.Connections = []browserConnection{{Target: "owned.test:8443", OutboundRemote: "192.0.2.1:8443"}, {Target: "owned.test:8443", OutboundRemote: "192.0.2.2:8443"}}
		if _, err := b.browserObservation(context.Background()); err == nil || !strings.Contains(err.Error(), "path changed") {
			t.Fatalf("mixed paths accepted: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := b.browserObservation(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestBrowserCaptureCoverageReflectsRetainedPhases(t *testing.T) {
	phases := []experiment.LiveCapture{{Phase: "original", FileID: "a", Packets: 4}, {Phase: "result", FileID: "b"}}
	if s := browserCaptureCoverage(phases, "DIRECT"); !strings.Contains(s, "original") || strings.Contains(s, "result") {
		t.Fatal(s)
	}
	phases[1].Packets = 2
	if s := browserCaptureCoverage(phases, "VPN_PROXY"); !strings.Contains(s, "original and result") || !strings.Contains(s, "Local proxy") {
		t.Fatal(s)
	}
}
