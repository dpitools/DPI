package experiment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/networkengine"
	"medodpi/internal/protocol/quicengine"
	"medodpi/internal/protocol/tcpanalysis"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func expansionAnalysis(t *testing.T, id, variant int, protocol string) (advancedArtifacts, differential.Report) {
	t.Helper()
	c := defaults(Config{Method: id, Variant: variant, Trials: 1, Protocol: protocol})
	if _, err := Validate(c); err != nil {
		t.Fatal(err)
	}
	a, err := makeAdvancedArtifacts(c)
	if err != nil {
		t.Fatal(err)
	}
	profiles := advancedProfiles(c, a.Protocol)
	if id == 47 {
		profiles = []string{"first-arrival", "last-arrival"}
	}
	r, err := AnalyzeProtocol(context.Background(), a.Protocol, a.Input, profiles, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Observe == nil || a.Observe(r) == nil {
		t.Fatal("missing independent method observation")
	}
	return a, r
}

func TestExpansionEveryVariantExecutesPersistsAndRejectsInvalidConfiguration(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for _, method := range Methods() {
		if method.ID < 47 {
			continue
		}
		t.Run(fmt.Sprint(method.ID), func(t *testing.T) {
			for variant := range method.Variants {
				r, err := m.Run(Config{Method: method.ID, Variant: variant, Trials: 1})
				if err != nil {
					t.Fatalf("variant %d: %v", variant, err)
				}
				if r.Method != method.ID || r.MethodObservations == nil || r.Analysis == nil || r.Endpoint != nil || len(r.Artifacts) < 5 {
					t.Fatalf("bad execution %d: %+v", variant, r)
				}
				raw, err := db.Get("experiment", r.ID)
				if err != nil || !bytes.Contains(raw, []byte(r.Name)) {
					t.Fatal("SQLite identity lost", err)
				}
				input, err := os.ReadFile(filepath.Join(dir, "experiments", fmt.Sprintf("method%02d", method.ID), r.ID, "input.bin"))
				if err != nil || hashBytes(input) != r.Comparison.(differential.Report).ArtifactSHA256 {
					t.Fatal("preserved specimen/hash mismatch", err)
				}
			}
			for _, c := range []Config{{Method: method.ID, Variant: len(method.Variants)}, {Method: method.ID, InputBase64: "!invalid"}, {Method: method.ID, Trials: 101}, {Method: method.ID, ParserProfiles: []string{"unknown"}}} {
				if _, err := m.Run(c); err == nil {
					t.Fatalf("accepted invalid config: %+v", c)
				}
			}
		})
	}
	for _, id := range []int{0, MethodCount + 1, MethodCount + 2} {
		if _, err := m.Run(Config{Method: id}); err == nil {
			t.Fatal("reserved/unknown method executed", id)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.RunContext(ctx, Config{Method: 47}); err == nil {
		t.Fatal("cancelled run executed")
	}
}

func Test47SegmentationOrderingGapsAndPolicyConflicts(t *testing.T) {
	_, base := expansionAnalysis(t, 47, 0, "")
	_, split := expansionAnalysis(t, 47, 1, "")
	_, order := expansionAnalysis(t, 47, 2, "")
	for _, r := range []differential.Report{split, order} {
		left, _ := json.Marshal(base.Results[0].Normalized)
		right, _ := json.Marshal(r.Results[0].Normalized)
		if !bytes.Equal(left, right) {
			t.Fatal("segmentation/order changed contiguous bytes")
		}
	}
	for _, variant := range []int{3, 4} {
		_, r := expansionAnalysis(t, 47, variant, "")
		if !r.Results[0].Complete {
			t.Fatal("identical retransmission incomplete")
		}
	}
	_, gap := expansionAnalysis(t, 47, 5, "")
	if gap.Results[0].Complete {
		t.Fatal("gap reported complete")
	}
	for _, variant := range []int{6, 7} {
		_, r := expansionAnalysis(t, 47, variant, "")
		if len(r.Differences) == 0 {
			t.Fatal("conflicting synthetic/control bytes silently resolved")
		}
	}
	_, flows := expansionAnalysis(t, 47, 8, "")
	if len(flows.Results[0].Fields["TCP"].(tcpanalysis.Report).Flows) != 2 {
		t.Fatal("simultaneous flows merged")
	}
}

func Test48IPv4IPv6FragmentReassembly(t *testing.T) {
	for _, protocol := range []string{"ipv4", "ipv6"} {
		for _, variant := range []int{1, 2} {
			_, r := expansionAnalysis(t, 48, variant, protocol)
			groups := r.Results[0].Fields["FragmentGroups"].([]networkengine.Group)
			if len(groups) != 1 || !groups[0].Complete || string(groups[0].Reassembled) != "0123456789abcdefghijklmnopqrstuv" {
				t.Fatalf("%s/%d: %+v", protocol, variant, groups)
			}
		}
		for _, variant := range []int{3, 4, 5, 6, 7, 8} {
			_, r := expansionAnalysis(t, 48, variant, protocol)
			if r.Results[0].Complete {
				t.Fatalf("%s/%d invalid fragment complete", protocol, variant)
			}
			for _, g := range r.Results[0].Fields["FragmentGroups"].([]networkengine.Group) {
				if len(g.Reassembled) > 0 {
					t.Fatal("invented complete datagram")
				}
			}
		}
	}
}

func Test49ExtensionChainsAndAtomicFragments(t *testing.T) {
	for _, variant := range []int{0, 1, 2, 3, 4, 5, 6} {
		_, r := expansionAnalysis(t, 49, variant, "")
		if !r.Results[0].Complete {
			t.Fatalf("valid extension variant %d rejected: %+v", variant, r.Results[0].Errors)
		}
	}
	_, r := expansionAnalysis(t, 49, 5, "")
	p := r.Results[0].Fields["Packets"].([]networkengine.Datagram)
	if len(p) != 1 || !p[0].Headers[0].Atomic {
		t.Fatal("atomic fragment not recognized")
	}
	for _, variant := range []int{7, 8, 9, 10} {
		_, r := expansionAnalysis(t, 49, variant, "")
		if r.Results[0].Complete || len(r.Results[0].Errors) == 0 {
			t.Fatal("malformed extension accepted", variant)
		}
	}
}

func Test50UDPDeclaredCapturedPaddingAndChecksums(t *testing.T) {
	for _, variant := range []int{0, 1} {
		_, r := expansionAnalysis(t, 50, variant, "")
		u := r.Results[0].Fields["UDP"].([]networkengine.UDP)[0]
		if !r.Results[0].Complete || u.Checksum != "valid" || string(u.Payload) != "UDP_CONTROL" {
			t.Fatalf("control %d: %+v", variant, u)
		}
	}
	_, r := expansionAnalysis(t, 50, 2, "")
	u := r.Results[0].Fields["UDP"].([]networkengine.UDP)[0]
	if len(u.Payload) != 0 || string(u.Trailing) != "UDP_CONTROL" || len(r.Differences) == 0 {
		t.Fatal("declared/captured differential lost")
	}
	for _, variant := range []int{3, 4, 5, 7, 8, 9} {
		_, r := expansionAnalysis(t, 50, variant, "")
		if r.Results[0].Complete {
			t.Fatal("invalid UDP reported complete", variant)
		}
	}
	_, r = expansionAnalysis(t, 50, 6, "")
	p := r.Results[0].Fields["Packets"].([]networkengine.Datagram)[0]
	if !bytes.HasSuffix(p.Trailing, []byte("PADDING")) {
		t.Fatal("Ethernet trailing bytes lost")
	}
	_, r = expansionAnalysis(t, 50, 10, "ipv6")
	if r.Results[0].Complete {
		t.Fatal("IPv6 zero checksum accepted")
	}
}

func Test51And52TLSFramingAndHandshakeState(t *testing.T) {
	for _, id := range []int{51, 52} {
		_, r := expansionAnalysis(t, id, 0, "")
		if !r.Results[0].Complete {
			t.Fatal("TLS control failed", id)
		}
	}
	for _, variant := range []int{1, 3, 4, 7} {
		_, r := expansionAnalysis(t, 51, variant, "")
		v, _ := json.Marshal(tlsSequenceObservation(r))
		if !bytes.Contains(v, []byte("NOT_ESTABLISHED_BY_PARSER")) {
			t.Fatal("syntax claimed session success")
		}
	}
	for _, variant := range []int{2, 5, 6} {
		_, r := expansionAnalysis(t, 51, variant, "")
		if r.Results[0].Complete {
			t.Fatal("incomplete/interrupted record accepted", variant)
		}
	}
	for _, variant := range []int{1, 2, 4, 5, 6, 8, 9, 10} {
		_, r := expansionAnalysis(t, 52, variant, "")
		if r.Results[0].Complete {
			t.Fatal("type/length inconsistency accepted", variant)
		}
	}
	_, r := expansionAnalysis(t, 52, 7, "")
	hs := r.Results[0].Fields["Handshakes"].([]packet.TLSHandshake)
	if !r.Results[0].Complete || len(hs) != 1 || len(hs[0].RecordIndices) != 2 {
		t.Fatal("cross-record handshake lost")
	}
}

func Test53RawNamesAndStructuralErrors(t *testing.T) {
	for _, variant := range []int{0, 1, 2, 3, 4, 6, 7, 8} {
		_, r := expansionAnalysis(t, 53, variant, "")
		if !r.Results[0].Complete {
			t.Fatalf("structural specimen %d: %+v", variant, r.Results[0].Errors)
		}
	}
	for _, variant := range []int{5, 9, 10, 11, 12, 13} {
		_, r := expansionAnalysis(t, 53, variant, "")
		if r.Results[0].Complete {
			t.Fatal("invalid structure accepted", variant)
		}
	}
	a, r := expansionAnalysis(t, 53, 4, "")
	hs := r.Results[0].Fields["Handshakes"].([]packet.TLSHandshake)
	if !bytes.Contains(hs[0].ClientHello.RawSNI, []byte{0}) {
		t.Fatal("raw null byte sanitized")
	}
	b, _ := json.Marshal(a.Observe(r))
	if !bytes.Contains(b, []byte(`"HostnameValid":false`)) {
		t.Fatal("null hostname treated as valid")
	}
}

func Test54HostBoundaryReconstructionAndEndpoint(t *testing.T) {
	for _, variant := range []int{0, 1, 2, 8} {
		_, r := expansionAnalysis(t, 54, variant, "")
		if !r.Results[0].Complete {
			t.Fatal("complete segmented request failed", variant)
		}
		b, _ := json.Marshal(r.Results[0].Fields)
		if !bytes.Contains(b, []byte("example.test")) {
			t.Fatal("reconstructed Host lost")
		}
	}
	for _, variant := range []int{5, 9} {
		_, r := expansionAnalysis(t, 54, variant, "")
		if r.Results[0].Complete {
			t.Fatal("incomplete request complete", variant)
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
	r, err := m.Run(Config{Method: 54, Variant: 1, SegmentSize: 3, Trials: 1, Execution: "local-endpoint", Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Endpoint == nil || !r.Endpoint.ApplicationSucceeded || r.Endpoint.Host != "example.test" || r.Endpoint.WriteChunks < 2 {
		t.Fatalf("missing controlled backend evidence: %+v", r.Endpoint)
	}
}

func TestExpansionTLSLoopbackControlAndRejectedFraming(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	m := NewManager(dir, db)
	defer m.Close()
	for _, id := range []int{51, 52, 53} {
		r, err := m.Run(Config{Method: id, Trials: 1, Execution: "local-endpoint", Confirmed: true})
		if err != nil {
			t.Fatal(err)
		}
		if r.Endpoint == nil || !r.Endpoint.HandshakeComplete || !r.Endpoint.ApplicationSucceeded || !strings.Contains(r.Endpoint.Version, "TLS") {
			t.Fatalf("real TLS control failed %d: %+v", id, r.Endpoint)
		}
	}
	r, err := m.Run(Config{Method: 52, Variant: 9, Trials: 1, Execution: "local-endpoint", Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Endpoint == nil || r.Endpoint.HandshakeComplete || r.Endpoint.ApplicationSucceeded || !r.BaselineEndpoint.ApplicationSucceeded {
		t.Fatal("malformed record falsely accepted")
	}
}

func TestExpansionCustomInputsAndCompositeRegression(t *testing.T) {
	request := []byte("GET /custom HTTP/1.1\r\nHost: custom.test\r\n\r\n")
	for _, id := range []int{47, 54} {
		a, err := makeAdvancedArtifacts(defaults(Config{Method: id, InputBase64: base64.StdEncoding.EncodeToString(request), SegmentSize: 5}))
		if err != nil {
			t.Fatal(err)
		}
		r := tcpStreamInterpret(a.Input, "first-arrival", false)
		b, _ := json.Marshal(r.Normalized)
		if len(b) == 0 || !r.Complete {
			t.Fatal("custom stream missing")
		}
	}
	r, err := AnalyzeTCPIPComposite(context.Background(), Config{Trials: 1})
	if err != nil || len(r.Components) != 3 || r.Combined == nil {
		t.Fatal("composite missing", err)
	}
	for i, id := range []int{3, 6, 35} {
		if r.Components[i].Method != id || len(r.Components[i].Comparison.Results) == 0 {
			t.Fatal("component overwritten")
		}
	}
	for _, variant := range []int{3, 4, 5, 6} {
		a, err := makeAdvancedArtifacts(defaults(Config{Method: 38, Variant: variant}))
		if err != nil {
			t.Fatal(err)
		}
		report := packet.AnalyzeTLS(a.Input, 0)
		if len(report.Handshakes) != 1 || report.Handshakes[0].ClientHello == nil {
			t.Fatal("version field variant lost", variant)
		}
	}
	for _, variant := range []int{0, 1, 2} {
		_, r := expansionAnalysis(t, 35, variant, "")
		if len(r.Results) == 0 {
			t.Fatal("closure event missing")
		}
	}
	for _, variant := range []int{0, 2, 3, 4, 9} {
		a, err := makeAdvancedArtifacts(defaults(Config{Method: 46, Variant: variant}))
		if err != nil {
			t.Fatal(err)
		}
		q := quicengine.Analyze(a.Input, "strict")
		if variant == 4 && q.Complete {
			t.Fatal("missing QUIC range complete")
		}
	}
	for _, id := range []int{24, 28} {
		for variant := 4; variant <= 8; variant++ {
			expansionAnalysis(t, id, variant, "")
		}
	}
}
