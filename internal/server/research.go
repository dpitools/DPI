package server

import (
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/dnsengine"
	"medodpi/internal/protocol/httpengine"
	"medodpi/internal/protocol/quicengine"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type parserComparison = experiment.ComparisonRecord

func parserProfiles() []differential.Profile {
	out := []differential.Profile{}
	for _, group := range []struct {
		protocol string
		profiles []differential.Profile
	}{{"HTTP", httpengine.Profiles()}, {"DNS", dnsengine.Profiles()}} {
		for _, p := range group.profiles {
			p.ID = group.protocol + "." + p.ID
			out = append(out, p)
		}
	}
	for _, p := range []struct{ protocol, id, name, limits string }{{"TLS", "stream", "Shared TLS record and handshake reconstruction", "Plaintext handshake metadata; no encrypted application decryption"}, {"TLS", "record-local-hypothesis", "Record-local observer hypothesis", "Deliberately omits cross-record handshakes; not a standards-compliant endpoint"}, {"QUIC", "strict", "QUICv1 authenticated Initial / strict CRYPTO", "Only public Initial keys; no endpoint identity or TLS completion proof"}, {"QUIC", "last-arrival", "QUIC CRYPTO last-arrival hypothesis", "Conflicting overlap policy is a synthetic observer model"}, {"RECOGNITION", "prefix", "Prefix-only protocol recognizer", "Model-only allowlist; no cooperating relay"}, {"RECOGNITION", "staged", "Staged protocol recognizer", "Protocol transitions are observations of supplied bytes, not active adaptation"}, {"TCP", "shared-observer", "Shared passive TCP observer", "Inference from captured sequences/windows; origin remains unproven"}} {
		out = append(out, differential.Profile{ID: p.protocol + "." + p.id, Name: p.name, Implementation: "MedoDPI shared protocol engine", Version: "1", Protocols: []string{p.protocol}, Limitations: p.limits, Experimental: strings.Contains(p.id, "hypothesis") || p.id == "prefix" || p.id == "last-arrival"})
	}
	for protocol, profiles := range map[string][]string{"TCP": {"first-arrival", "last-arrival"}, "HTTP-STREAM": {"first-arrival", "last-arrival", "packet-local-hypothesis"}, "IP": {"strict", "last-arrival-hypothesis"}, "IPV6": {"strict", "last-arrival-hypothesis"}, "UDP": {"strict", "capture-boundary-hypothesis"}, "TCP-URG": {"rfc9293", "legacy-last-octet-hypothesis"}, "TCP-SYN-DATA": {"rfc9293", "syn-header-only-hypothesis"}, "TCP-MSS": {"rfc9293", "fixed-header-hypothesis"}} {
		for _, id := range profiles {
			out = append(out, differential.Profile{ID: protocol + "." + id, Name: protocol + " / " + id, Implementation: "MedoDPI shared offline engines", Version: "1", Protocols: []string{protocol}, Limitations: "Offline policy comparison; no endpoint acceptance implied", Experimental: strings.Contains(id, "hypothesis") || id == "last-arrival"})
		}
	}
	return out
}
func (s *Server) record(w http.ResponseWriter, kind, id string) (json.RawMessage, bool) {
	raw, e := s.Store.Get(kind, id)
	if e == sql.ErrNoRows {
		failure(w, 404, fmt.Errorf("record not found"))
		return nil, false
	}
	if e != nil {
		failure(w, 500, e)
		return nil, false
	}
	return raw, true
}
func (s *Server) seedResearch() error {
	for _, p := range parserProfiles() {
		if e := s.Store.Put("parser_profile", p.ID, p); e != nil {
			return e
		}
	}
	for _, d := range experiment.Dependencies() {
		if e := s.Store.Put("dependency", d.ID, d); e != nil {
			return e
		}
	}
	seen := map[string]bool{}
	for _, method := range experiment.Methods() {
		if !seen[method.Type] {
			seen[method.Type] = true
			if e := s.Store.Put("experiment_type", method.Type, map[string]string{"ID": method.Type}); e != nil {
				return e
			}
		}
		for _, reference := range method.References {
			if e := s.Store.Put("research_source", reference.ID, reference); e != nil {
				return e
			}
		}
	}
	for _, evidence := range experiment.ResearchEvidence() {
		if id, ok := evidence["ID"].(string); ok {
			if e := s.Store.Put("evidence", id, evidence); e != nil {
				return e
			}
		}
	}
	return nil
}
func protocolName(v string) string {
	v = strings.ToUpper(v)
	if strings.HasPrefix(v, "HTTP") && v != "HTTP-STREAM" {
		return "HTTP"
	}
	return v
}
func (s *Server) researchRoutes() {
	mux := s.ResearchMux
	mux.HandleFunc("POST /api/v1/experiments/chain/compatibility", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Steps []experiment.ChainStep }
		if !body(w, r, &request) {
			return
		}
		check, err := experiment.CheckChain(request.Steps)
		if err != nil {
			failure(w, 400, err)
			return
		}
		respond(w, check)
	})
	mux.HandleFunc("POST /api/v1/experiments/chain/run", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Steps     []experiment.ChainStep
			Confirmed bool
		}
		if !body(w, r, &request) {
			return
		}
		config := experiment.Config{Method: 37, Variant: 2, Chain: request.Steps, Execution: "local-endpoint", Trials: 1, Confirmed: request.Confirmed, TimeoutMS: 15000}
		if len(config.Chain) < 2 {
			failure(w, 400, fmt.Errorf("select at least two chain steps"))
			return
		}
		result, err := s.runExperiment(r.Context(), config)
		if err != nil {
			failure(w, 400, err)
			return
		}
		respond(w, result)
	})
	mux.HandleFunc("GET /api/v1/research/scenarios/tcp-ip-composite", func(w http.ResponseWriter, r *http.Request) {
		v, e := experiment.AnalyzeTCPIPComposite(r.Context(), experiment.Config{Trials: 1})
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, v)
	})
	mux.HandleFunc("GET /api/v1/research/catalogue", func(w http.ResponseWriter, r *http.Request) { respond(w, experiment.Methods()) })
	mux.HandleFunc("GET /api/v1/research/catalogue/{id}", func(w http.ResponseWriter, r *http.Request) {
		m, e := experiment.MethodByKey(r.PathValue("id"))
		if e != nil {
			failure(w, 404, e)
			return
		}
		respond(w, m)
	})
	mux.HandleFunc("GET /api/v1/research/categories", func(w http.ResponseWriter, r *http.Request) {
		type category struct {
			ID, Name string
			Count    int
		}
		out := []category{}
		indices := map[string]int{}
		for _, m := range experiment.Methods() {
			i, ok := indices[m.Category]
			if !ok {
				i = len(out)
				indices[m.Category] = i
				out = append(out, category{ID: m.Category, Name: m.Category})
			}
			out[i].Count++
		}
		respond(w, out)
	})
	mux.HandleFunc("GET /api/v1/research/evidence", func(w http.ResponseWriter, r *http.Request) { respond(w, experiment.ResearchEvidence()) })
	mux.HandleFunc("GET /api/v1/research/dependencies", func(w http.ResponseWriter, r *http.Request) { respond(w, experiment.Dependencies()) })
	mux.HandleFunc("GET /api/v1/parsers", func(w http.ResponseWriter, r *http.Request) { respond(w, parserProfiles()) })
	mux.HandleFunc("GET /api/v1/parsers/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, p := range parserProfiles() {
			if p.ID == r.PathValue("id") {
				respond(w, p)
				return
			}
		}
		failure(w, 404, fmt.Errorf("parser profile not found"))
	})
	// The GET profile wildcard also matches "compare". Keep the endpoint's
	// method error explicit so a mistyped request cannot look like a missing profile.
	mux.HandleFunc("GET /api/v1/parsers/compare", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "POST")
		failure(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
	})
	mux.HandleFunc("POST /api/v1/parsers/compare", s.compareParsers)
	mux.HandleFunc("GET /api/v1/parsers/comparisons", func(w http.ResponseWriter, r *http.Request) {
		rows, e := s.Store.List("parser_comparison")
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, rows)
	})
	mux.HandleFunc("GET /api/v1/parsers/comparisons/{id}", func(w http.ResponseWriter, r *http.Request) {
		if raw, ok := s.record(w, "parser_comparison", r.PathValue("id")); ok {
			respond(w, raw)
		}
	})
	mux.HandleFunc("GET /api/v1/parsers/comparisons/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := s.record(w, "parser_comparison", r.PathValue("id"))
		if !ok {
			return
		}
		var record parserComparison
		if json.Unmarshal(raw, &record) != nil || record.Artifact.Name == "" {
			failure(w, 404, fmt.Errorf("standalone comparison artifact unavailable; use experiment artifacts"))
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=input.bin")
		if record.ExperimentID != "" {
			raw, ok := s.record(w, "experiment", record.ExperimentID)
			if !ok {
				return
			}
			var result experiment.Result
			if json.Unmarshal(raw, &result) != nil {
				failure(w, 500, fmt.Errorf("invalid experiment record"))
				return
			}
			http.ServeFile(w, r, filepath.Join(s.Root, "experiments", fmt.Sprintf("method%02d", result.Method), result.ID, "input.bin"))
			return
		}
		http.ServeFile(w, r, filepath.Join(s.Root, "parser-comparisons", record.ID+".bin"))
	})
	mux.HandleFunc("GET /api/v1/experiments/compatibility", func(w http.ResponseWriter, r *http.Request) {
		id, e := strconv.Atoi(r.URL.Query().Get("method"))
		if e != nil {
			failure(w, 400, fmt.Errorf("method is required"))
			return
		}
		respond(w, experiment.CheckCompatibility(id, r.URL.Query().Get("mode")))
	})
	mux.HandleFunc("GET /api/v1/experiments/capabilities", func(w http.ResponseWriter, r *http.Request) {
		respond(w, experiment.CapabilityMatrix())
	})
	mux.HandleFunc("POST /api/v1/experiments/validate", func(w http.ResponseWriter, r *http.Request) {
		var c experiment.Config
		if !body(w, r, &c) {
			return
		}
		check, e := experiment.Validate(c)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, check)
	})
	mux.HandleFunc("GET /api/v1/experiments/status", func(w http.ResponseWriter, r *http.Request) { respond(w, s.Experiments.Status()) })
	mux.HandleFunc("GET /api/v1/experiments/runs", func(w http.ResponseWriter, r *http.Request) {
		rows, e := s.Store.List("experiment")
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, rows)
	})
	mux.HandleFunc("GET /api/v1/experiments/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		if raw, ok := s.record(w, "experiment", r.PathValue("id")); ok {
			respond(w, raw)
		}
	})
	mux.HandleFunc("GET /api/v1/experiments/runs/{id}/artifacts", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := s.record(w, "experiment", r.PathValue("id"))
		if !ok {
			return
		}
		var result experiment.Result
		if e := json.Unmarshal(raw, &result); e != nil {
			failure(w, 500, e)
			return
		}
		if result.Artifacts == nil {
			result.Artifacts = []experiment.Artifact{}
		}
		respond(w, result.Artifacts)
	})
	mux.HandleFunc("GET /api/v1/experiments/runs/{id}/artifacts/{name}", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := s.record(w, "experiment", r.PathValue("id"))
		if !ok {
			return
		}
		var result experiment.Result
		if json.Unmarshal(raw, &result) != nil {
			failure(w, 500, fmt.Errorf("invalid saved result"))
			return
		}
		for _, a := range result.Artifacts {
			if a.Name == r.PathValue("name") && a.Name == filepath.Base(a.Name) && len(result.ID) == 24 && !strings.ContainsAny(result.ID, "/\\.") {
				w.Header().Set("Content-Disposition", "attachment; filename="+a.Name)
				w.Header().Set("Content-Type", a.MediaType)
				http.ServeFile(w, r, filepath.Join(s.Root, "experiments", fmt.Sprintf("method%02d", result.Method), result.ID, a.Name))
				return
			}
		}
		failure(w, 404, fmt.Errorf("artifact not found"))
	})
	mux.HandleFunc("GET /api/v1/research/quic/capability", func(w http.ResponseWriter, r *http.Request) { respond(w, quicengine.MigrationCapability()) })
	mux.HandleFunc("GET /api/v1/research/quic/connections", func(w http.ResponseWriter, r *http.Request) {
		rows, e := s.engine(r).Snapshot("udp", nil)
		if e != nil {
			failure(w, 400, e)
			return
		}
		tracker := quicengine.NewTracker()
		for _, p := range rows {
			if len(p.Payload) < 7 || p.Payload[0]&0xc0 != 0xc0 {
				continue
			}
			header, e := quicengine.ParseHeader(p.Payload, 0)
			if e != nil || header.DestinationCID == "" {
				continue
			}
			_, _ = tracker.Observe(quicengine.PathObservation{DestinationCID: header.DestinationCID, SourceCID: header.SourceCID, LocalAddress: net.JoinHostPort(p.Source, strconv.Itoa(int(p.SrcPort))), PeerAddress: net.JoinHostPort(p.Destination, strconv.Itoa(int(p.DstPort))), Time: p.Timestamp})
		}
		respond(w, map[string]any{"Connections": tracker.Connections(), "Coverage": "Retained long-header packets only; visible CID and path changes are unvalidated observations", "Capability": quicengine.MigrationCapability()})
	})
	mux.HandleFunc("GET /api/v1/flows/{id}/protocol-analysis", s.flowProtocolAnalysis)
	mux.HandleFunc("GET /api/v1/packets/{id}/protocol-analysis", s.packetProtocolAnalysis)
}
func (s *Server) compareParsers(w http.ResponseWriter, r *http.Request) {
	var value struct {
		Protocol, Input, InputBase64, Transport string
		Profiles                                []string
	}
	if !body(w, r, &value) {
		return
	}
	input := []byte(value.Input)
	if value.Input != "" && value.InputBase64 != "" {
		failure(w, 400, fmt.Errorf("supply text or base64, not both"))
		return
	}
	if value.InputBase64 != "" {
		var e error
		input, e = base64.StdEncoding.DecodeString(value.InputBase64)
		if e != nil {
			failure(w, 400, fmt.Errorf("invalid base64 input"))
			return
		}
	}
	value.Protocol = protocolName(value.Protocol)
	for i, p := range value.Profiles {
		if prefix, suffix, ok := strings.Cut(p, "."); ok {
			if prefix != value.Protocol {
				failure(w, 400, fmt.Errorf("profile protocol mismatch"))
				return
			}
			value.Profiles[i] = suffix
		}
	}
	if e := experiment.ValidateProfiles(value.Protocol, value.Profiles); e != nil {
		failure(w, 400, e)
		return
	}
	comparison, e := experiment.AnalyzeProtocol(r.Context(), value.Protocol, input, value.Profiles, value.Transport)
	if e != nil {
		failure(w, 400, e)
		return
	}
	id := capture.ID()
	dir := filepath.Join(s.Root, "parser-comparisons")
	if e = os.MkdirAll(dir, 0700); e != nil {
		failure(w, 500, e)
		return
	}
	path := filepath.Join(dir, id+".bin")
	if e = os.WriteFile(path, input, 0600); e != nil {
		failure(w, 500, e)
		return
	}
	record := parserComparison{ID: id, Created: time.Now().UTC(), Report: comparison, Artifact: experiment.Artifact{ID: id, Name: "input.bin", Bytes: int64(len(input)), SHA256: comparison.ArtifactSHA256, MediaType: "application/octet-stream", Coverage: "Original supplied input; no transmission or endpoint result"}}
	if e = s.Store.Put("parser_comparison", id, record); e != nil {
		os.Remove(path)
		failure(w, 500, e)
		return
	}
	respond(w, record)
}
func (s *Server) flowProtocolAnalysis(w http.ResponseWriter, r *http.Request) {
	streams := s.engine(r).Stream(r.PathValue("id"), "first")
	if streams == nil {
		failure(w, 404, fmt.Errorf("flow not retained"))
		return
	}
	protocol := protocolName(r.URL.Query().Get("protocol"))
	if protocol == "" {
		failure(w, 400, fmt.Errorf("choose HTTP, DNS or TLS for this TCP stream"))
		return
	}
	out := []any{}
	for _, stream := range streams {
		if stream.Gaps > 0 || stream.Truncated {
			failure(w, 409, fmt.Errorf("capture gaps or retention limits prevent complete protocol analysis"))
			return
		}
		input, e := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
		if e != nil {
			failure(w, 500, e)
			return
		}
		if len(input) == 0 {
			continue
		}
		report, e := experiment.AnalyzeProtocol(r.Context(), protocol, input, nil, "tcp")
		if e != nil {
			failure(w, 400, e)
			return
		}
		out = append(out, map[string]any{"Direction": stream.Direction, "Analysis": report, "Evidence": "Shared first-arrival TCP reconstruction; stream fields have logical offsets"})
	}
	respond(w, out)
}
func (s *Server) packetProtocolAnalysis(w http.ResponseWriter, r *http.Request) {
	id, e := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if e != nil {
		failure(w, 400, e)
		return
	}
	p := s.engine(r).Packet(id)
	if p == nil {
		failure(w, 404, fmt.Errorf("packet no longer retained"))
		return
	}
	protocol := protocolName(r.URL.Query().Get("protocol"))
	if protocol == "" {
		protocol = protocolName(p.Protocol)
	}
	transport := strings.ToLower(p.Transport)
	report, e := experiment.AnalyzeProtocol(r.Context(), protocol, p.Payload, nil, transport)
	if e != nil {
		failure(w, 400, e)
		return
	}
	respond(w, report)
}
