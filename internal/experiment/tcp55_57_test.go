package experiment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/tcpanalysis"
	"medodpi/internal/storage"
	"os"
	"strings"
	"testing"
)

func tcpResearchAnalysis(t *testing.T, c Config) (advancedArtifacts, differential.Report) {
	t.Helper()
	c = defaults(c)
	if _, err := Validate(c); err != nil {
		t.Fatal(err)
	}
	a, err := makeAdvancedArtifacts(c)
	if err != nil {
		t.Fatal(err)
	}
	r, err := AnalyzeProtocol(context.Background(), a.Protocol, a.Input, advancedProfiles(c, a.Protocol), "")
	if err != nil {
		t.Fatal(err)
	}
	return a, r
}

func Test55UrgentMarksDoNotReplaceOrdinaryStream(t *testing.T) {
	payload := "ABCDEFGHIJKL"
	pointer := uint16(4)
	_, r := tcpResearchAnalysis(t, Config{Method: 55, Variant: 2, Payload: payload, TCPResearch: &TCPResearchConfig{UrgentPointer: &pointer}})
	for i, want := range []uint32{1005, 1006} {
		marks := r.Results[i].Fields["UrgentIndications"].([]UrgentObservation)
		last := marks[len(marks)-1]
		if last.Mark == nil || *last.Mark != want || !last.URG || last.Pointer != 4 || string(last.InlineProjection) != payload {
			t.Fatalf("profile %d: %+v", i, last)
		}
		if len(last.SeparateOctetProjection) != len(payload)-1 {
			t.Fatal("OOB model did not preserve separate ordinary stream")
		}
	}
	if len(r.Differences) == 0 {
		t.Fatal("urgent pointer conventions were collapsed")
	}
	for _, variant := range []int{0, 1} {
		_, v := tcpResearchAnalysis(t, Config{Method: 55, Variant: variant})
		for _, mark := range v.Results[0].Fields["UrgentIndications"].([]UrgentObservation) {
			if mark.Mark != nil {
				t.Fatal("non-URG pointer interpreted")
			}
		}
	}
	for _, variant := range []int{5, 6, 7} {
		_, v := tcpResearchAnalysis(t, Config{Method: 55, Variant: variant, Payload: payload})
		s := v.Results[0].Fields["ReconstructedStreams"].([]TCPStreamObservation)
		if len(s) != 1 || string(s[0].Bytes) != payload || !v.Results[0].Complete {
			t.Fatalf("reconstruction variant %d: %+v", variant, v.Results[0])
		}
	}
	for _, variant := range []int{10, 11, 12, 13} {
		_, v := tcpResearchAnalysis(t, Config{Method: 55, Variant: variant})
		if v.Results[0].Complete {
			t.Fatal("incomplete/invalid urgent observation complete", variant)
		}
	}
	for variant, want := range map[int]string{8: "ADVANCING", 9: "RECEDING_OR_REORDERED"} {
		_, v := tcpResearchAnalysis(t, Config{Method: 55, Variant: variant})
		m := v.Results[0].Fields["UrgentIndications"].([]UrgentObservation)
		if m[len(m)-1].Update != want {
			t.Fatal("urgent update lost", variant)
		}
	}
	_, wrap := tcpResearchAnalysis(t, Config{Method: 55, Variant: 2, Seq: 0xfffffffe, TCPResearch: &TCPResearchConfig{UrgentPointer: &pointer}})
	m := wrap.Results[0].Fields["UrgentIndications"].([]UrgentObservation)
	if *m[len(m)-1].Mark != 2 {
		t.Fatal("urgent sequence wrapping broken")
	}
	for _, mode := range []string{"inline-hypothesis", "oob-hypothesis"} {
		a, v := tcpResearchAnalysis(t, Config{Method: 55, Variant: 2, TCPResearch: &TCPResearchConfig{ApplicationMode: mode}})
		raw, _ := json.Marshal(a.Observe(v))
		if !bytes.Contains(raw, []byte(mode)) || !bytes.Contains(raw, []byte("UNSUPPORTED_NOT_MEASURED")) {
			t.Fatal("app model mislabeled measured")
		}
	}
}

func Test56SYNDataSequenceSpaceAndTFODistinction(t *testing.T) {
	for _, variant := range []int{0, 1, 2, 3, 4, 6, 7, 11} {
		_, r := tcpResearchAnalysis(t, Config{Method: 56, Variant: variant, Payload: "SYN_BYTES"})
		hs := r.Results[0].Fields["Handshakes"].([]HandshakeObservation)
		if len(hs) != 1 || !hs[0].Completed || !r.Results[0].Complete {
			t.Fatalf("variant %d handshake: %+v", variant, hs)
		}
	}
	_, ordinary := tcpResearchAnalysis(t, Config{Method: 56, Variant: 1, Payload: "SYN_BYTES"})
	syns := ordinary.Results[0].Fields["SYNData"].([]SYNObservation)
	if syns[0].PayloadStart != 1001 || syns[0].PayloadEnd != 1010 || syns[0].FastOpen != nil || !strings.Contains(syns[0].SemanticClass, "TRADITIONAL") {
		t.Fatalf("SYN data/TFO conflated: %+v", syns[0])
	}
	if ordinary.Results[0].Fields["Handshakes"].([]HandshakeObservation)[0].AcknowledgedSYNData != 9 {
		t.Fatal("SYN payload ACK not tracked")
	}
	for _, variant := range []int{3, 4} {
		_, r := tcpResearchAnalysis(t, Config{Method: 56, Variant: variant})
		s := r.Results[0].Fields["SYNData"].([]SYNObservation)[0]
		if s.FastOpen == nil || !s.FastOpen.Valid || s.ApplicationDelivery != "NOT_MEASURED" {
			t.Fatal("TFO evidence is wrong")
		}
		if variant == 3 && s.FastOpen.State != "COOKIE_REQUEST" {
			t.Fatal("empty cookie treated as accepted cookie")
		}
	}
	for _, variant := range []int{5, 8, 9, 10, 12} {
		_, r := tcpResearchAnalysis(t, Config{Method: 56, Variant: variant})
		if r.Results[0].Complete {
			t.Fatal("bad/incomplete handshake completed", variant)
		}
	}
	_, fallback := tcpResearchAnalysis(t, Config{Method: 56, Variant: 11, Payload: "FALLBACK"})
	hs := fallback.Results[0].Fields["Handshakes"].([]HandshakeObservation)[0]
	if hs.AcknowledgedSYNData != 0 || !hs.Completed {
		t.Fatal("SYN-only ACK fallback misrepresented")
	}
	for _, seq := range []uint32{0xfffffffe, 1001} {
		_, r := tcpResearchAnalysis(t, Config{Method: 56, Variant: 1, Seq: seq, Payload: "WRAP"})
		if !r.Results[0].Fields["Handshakes"].([]HandshakeObservation)[0].Completed {
			t.Fatal("wrap-aware SYN data handshake lost")
		}
	}
}

func Test57DirectionalMSSDefaultsHeadersMTUAndOffload(t *testing.T) {
	for _, variant := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 16} {
		_, r := tcpResearchAnalysis(t, Config{Method: 57, Variant: variant})
		if !r.Results[0].Complete {
			t.Fatalf("variant %d incomplete: %+v", variant, r.Results[0].Errors)
		}
	}
	_, r := tcpResearchAnalysis(t, Config{Method: 57, Variant: 6})
	segments := r.Results[0].Fields["ObservedSegmentation"].([]MSSSegmentObservation)
	if len(segments) != 2 || *segments[0].PeerAdvertisedMSS != 1200 || *segments[1].PeerAdvertisedMSS != 1460 {
		t.Fatalf("MSS direction lost: %+v", segments)
	}
	for _, version := range []int{4, 6} {
		_, r := tcpResearchAnalysis(t, Config{Method: 57, Variant: 3, TCPResearch: &TCPResearchConfig{IPVersion: version}})
		o := r.Results[0].Fields["ObservedSegmentation"].([]MSSSegmentObservation)[0]
		want := 536
		if version == 6 {
			want = 1220
		}
		if !o.DefaultUsed || *o.PeerSendUpperBound != want || o.EffectiveSendMSS != nil {
			t.Fatalf("default/unknown MTU wrong: %+v", o)
		}
	}
	for variant, overhead := range map[int]int{7: 12, 8: 4} {
		_, r := tcpResearchAnalysis(t, Config{Method: 57, Variant: variant})
		o := r.Results[0].Fields["ObservedSegmentation"].([]MSSSegmentObservation)[0]
		if *o.PeerSendUpperBound != 1200-overhead || len(r.Differences) == 0 {
			t.Fatal("option overhead ignored", variant, o)
		}
	}
	_, r = tcpResearchAnalysis(t, Config{Method: 57, Variant: 13})
	if r.Results[0].Complete || r.Results[0].Fields["ObservedSegmentation"].([]MSSSegmentObservation)[0].PeerHandshakeObserved {
		t.Fatal("invented missing peer MSS")
	}
	for _, variant := range []int{14, 15} {
		_, r := tcpResearchAnalysis(t, Config{Method: 57, Variant: variant})
		if r.Results[0].Complete || len(r.Results[0].Errors) == 0 {
			t.Fatal("invalid MSS accepted", variant)
		}
	}
	_, r = tcpResearchAnalysis(t, Config{Method: 57})
	v := r.Results[0].Fields["TCPState"].(tcpanalysis.Report)
	_, o, _ := mssObservations(v, "rfc9293", 576, "disabled")
	if *o[0].EffectiveSendMSS != 536 {
		t.Fatal("path MTU bound calculation wrong")
	}
	_, r = tcpResearchAnalysis(t, Config{Method: 57, Variant: 12})
	v = r.Results[0].Fields["TCPState"].(tcpanalysis.Report)
	_, o, _ = mssObservations(v, "rfc9293", 0, "possible")
	if o[0].Relation != "INCONCLUSIVE_OFFLOAD_CANDIDATE" || o[0].PayloadBytes == o[0].IPPacketBytes {
		t.Fatal("offload/packet-payload distinction lost")
	}
}

func TestTCP55Through57ConfigurationsImportedInputsAndEndpointFailure(t *testing.T) {
	zero := uint16(0)
	invalid := []Config{{Method: 55, Transport: "udp"}, {Method: 55, TCPResearch: &TCPResearchConfig{ApplicationMode: "measured"}}, {Method: 55, TCPResearch: &TCPResearchConfig{PathMTU: 1500}}, {Method: 56, TCPResearch: &TCPResearchConfig{CookieState: "valid"}}, {Method: 56, TCPResearch: &TCPResearchConfig{IPVersion: 7}}, {Method: 57, TCPResearch: &TCPResearchConfig{ClientMSS: &zero}}, {Method: 57, TCPResearch: &TCPResearchConfig{PathMTU: 2}}, {Method: 57, TCPResearch: &TCPResearchConfig{CaptureOffload: "invented"}}}
	for _, c := range invalid {
		if _, err := Validate(c); err == nil {
			t.Fatalf("accepted invalid method-specific config: %+v", c)
		}
	}
	for id := 55; id <= 57; id++ {
		a, _ := tcpResearchAnalysis(t, Config{Method: id})
		b, err := makeAdvancedArtifacts(defaults(Config{Method: id, InputBase64: base64.StdEncoding.EncodeToString(a.Input)}))
		if err != nil || !bytes.Equal(a.Input, b.Input) {
			t.Fatal("original PCAP changed", err)
		}
		for _, mode := range []string{"local-endpoint", "live"} {
			if _, err := Validate(Config{Method: id, Execution: mode, Confirmed: true}); err != nil {
				t.Fatalf("controlled live adapter rejected: method=%d mode=%s err=%v", id, mode, err)
			}
		}
		if _, err := Validate(Config{Method: id, Execution: "lab", Confirmed: true}); err == nil {
			t.Fatalf("unverified isolated lab accepted: method=%d", id)
		}
		if !CheckCompatibility(id, "local-endpoint").Available || !CheckCompatibility(id, "live").Available {
			t.Fatal("controlled live adapter not advertised")
		}
		_, r := tcpResearchAnalysis(t, Config{Method: id, TCPResearch: &TCPResearchConfig{IPVersion: 6}})
		if r.Results[0].Fields["Endpoint"].(TCPResearchEndpoint).Status != "UNSUPPORTED" {
			t.Fatal("endpoint invented")
		}
	}
	var c Config
	if json.Unmarshal([]byte(`{"Method":55,"TCPResearch":{"Unknown":1}}`), &c) == nil {
		t.Fatal("unknown nested config field accepted")
	}
}

func Test05And15OptionOrderingAndInvalidBoundaries(t *testing.T) {
	for _, id := range []int{5, 15} {
		start := 7
		if id == 15 {
			start = 2
		}
		offsets := map[int]bool{}
		for variant := start; variant < start+4; variant++ {
			c := defaults(Config{Method: id, Variant: variant})
			frames, err := Build(c)
			if err != nil {
				t.Fatal(err)
			}
			p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
			if variant == start+3 {
				if len(p.OptionErrors) == 0 {
					t.Fatal("invalid timestamp option accepted")
				}
			} else {
				if p.TSval == nil || *p.TSval != c.TSval || p.TSecr == nil || *p.TSecr != c.TSval-1 {
					t.Fatal("timestamp fields changed during reorder")
				}
				for _, o := range p.TCPOptions {
					if o.Kind == 8 {
						offsets[o.Offset] = true
					}
				}
			}
			baseline, _ := Baseline(c)
			r, err := AnalyzeScenario(c, baseline, frames)
			if err != nil || r.ObserverHypotheses == nil {
				t.Fatal("option observations missing", err)
			}
		}
		if len(offsets) < 3 {
			t.Fatal("option positions did not vary")
		}
	}
	good, _ := Build(defaults(Config{Method: 15, Variant: 1}))
	bad, _ := Build(defaults(Config{Method: 15}))
	if decodeTCPFixture(good[0]).Ack == decodeTCPFixture(bad[0]).Ack {
		t.Fatal("ACK control and corrupted ACK same")
	}
}

func Test54HostPaddingAndControlledBackend(t *testing.T) {
	for _, variant := range []int{10, 11, 12, 13, 14, 15, 16, 18, 19} {
		a, r := tcpResearchAnalysis(t, Config{Method: 54, Variant: variant, Padding: 128, SegmentSize: 11})
		if !r.Results[0].Complete {
			t.Fatalf("Host variant %d failed: %+v", variant, r.Results[0])
		}
		if variant == 10 && bytes.Equal(a.Baseline, a.Input) {
			t.Fatal("padded candidate replaced unpadded control")
		}
	}
	for _, variant := range []int{17, 20} {
		_, r := tcpResearchAnalysis(t, Config{Method: 54, Variant: variant, Padding: 128})
		if r.Results[0].Complete {
			t.Fatal("duplicate/incomplete padded Host accepted", variant)
		}
	}
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	r, err := m.Run(Config{Method: 54, Variant: 10, Padding: 128, SegmentSize: 7, Trials: 1, Execution: "local-endpoint", Confirmed: true})
	if err != nil || r.Endpoint == nil || !r.Endpoint.ApplicationSucceeded || r.Endpoint.Host != "example.test" {
		t.Fatal("backend did not confirm padded request", err)
	}
}

func TestPreserve54BaselineNamesAndUnaffectedImplementations(t *testing.T) {
	raw, err := os.ReadFile("../../docs/method_engine/BASELINE_54_IDENTITIES.json")
	if err != nil {
		t.Fatal(err)
	}
	var baseline []struct {
		ID     int
		Name   string
		SHA256 string
	}
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	for _, entry := range baseline {
		m, err := MethodByID(entry.ID)
		if err != nil || m.Name != entry.Name {
			t.Fatal("existing identity changed", entry.ID)
		}
		// Method42 now uses cancellable shared persistence (MEDO-BUG-0008).
		// Method52 now derives malformed extension offsets from the parsed actual
		// ClientHello; live record framing is covered by the TLS regression tests.
		// Its identity is still checked above; late-cancellation behavior is tested
		// through the actual migration runner in cancellation_regression_test.go.
		if entry.ID == 5 || entry.ID == 15 || entry.ID == 42 || entry.ID == 52 || entry.ID == 54 {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("method%02d.go", entry.ID))
		if err != nil || hashBytes(b) != entry.SHA256 {
			t.Fatal("unrelated method implementation changed", entry.ID)
		}
	}
}
