package experiment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"medodpi/internal/capture"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/dnsengine"
	"medodpi/internal/protocol/httpengine"
	"medodpi/internal/protocol/networkengine"
	"medodpi/internal/protocol/quicengine"
	"medodpi/internal/protocol/recognizer"
	"medodpi/internal/protocol/tcpanalysis"
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func advancedProfiles(c Config, protocol string) []string {
	if len(c.ParserProfiles) > 0 {
		return c.ParserProfiles
	}
	switch protocol {
	case "HTTP":
		return []string{"strict", "reference", "experimental-cl", "experimental-te"}
	case "DNS":
		return []string{"strict", "reference", "experimental"}
	case "TLS":
		return []string{"stream", "record-local-hypothesis"}
	case "QUIC":
		return []string{"strict", "last-arrival"}
	case "RECOGNITION":
		return []string{"prefix", "staged"}
	case "IP", "IPV6":
		return []string{"strict", "last-arrival-hypothesis"}
	case "UDP":
		return []string{"strict", "capture-boundary-hypothesis"}
	case "HTTP-STREAM":
		return []string{"first-arrival", "packet-local-hypothesis"}
	case "TCP-URG":
		return []string{"rfc9293", "legacy-last-octet-hypothesis"}
	case "TCP-SYN-DATA":
		return []string{"rfc9293", "syn-header-only-hypothesis"}
	case "TCP-MSS":
		return []string{"rfc9293", "fixed-header-hypothesis"}
	default:
		return []string{"shared-observer"}
	}
}
func tlsInterpret(input []byte, profile string) differential.Result {
	r := differential.NewResult("TLS", profile, "MedoDPI shared TLS engine", len(input))
	report := packet.AnalyzeTLS(input, 0)
	if profile != "stream" && profile != "strict" && profile != "record-local-hypothesis" {
		r.Error(0, "unknown TLS profile")
		return r
	}
	hellos := []any{}
	for _, h := range report.Handshakes {
		if profile == "record-local-hypothesis" && len(h.RecordIndices) > 1 {
			continue
		}
		if h.ClientHello != nil {
			hellos = append(hellos, map[string]any{"SNI": h.ClientHello.SNI, "ALPN": h.ClientHello.ALPN, "Extensions": h.ClientHello.Extensions, "Padding": h.ClientHello.PaddingLength})
		}
	}
	for _, rec := range report.Records {
		r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: fmt.Sprintf("record type=%d version=0x%04x", rec.Type, rec.Version), Start: rec.Offset, End: rec.Offset + rec.Length})
	}
	r.Fields = map[string]any{"Records": report.Records, "Handshakes": report.Handshakes, "ClientHellos": hellos}
	// Logical extension offsets are retained in Fields; interpretation comparison
	// uses decoded values so packet placement does not manufacture divergence.
	normalizedHellos := []any{}
	for _, v := range hellos {
		h := v.(map[string]any)
		normalizedHellos = append(normalizedHellos, map[string]any{"SNI": h["SNI"], "ALPN": h["ALPN"], "Padding": h["Padding"]})
	}
	r.Normalized = map[string]any{"ClientHellos": normalizedHellos, "Complete": report.Complete}
	for _, e := range report.Errors {
		r.Error(0, e)
	}
	r.Warnings = append(r.Warnings, report.Warnings...)
	if profile == "record-local-hypothesis" {
		r.Warnings = append(r.Warnings, "Experimental observer deliberately omits cross-record handshakes; not a standards-compliant TLS endpoint")
	}
	r.Finish(len(input), len(input))
	r.Complete = r.Complete && report.Complete
	return r
}
func AnalyzeProtocol(ctx context.Context, protocol string, input []byte, profiles []string, transport string) (differential.Report, error) {
	if len(input) > differential.MaxInput {
		return differential.Report{}, fmt.Errorf("input exceeds 1 MiB")
	}
	if len(profiles) == 0 {
		profiles = advancedProfiles(Config{}, protocol)
	}
	if len(profiles) > 8 {
		return differential.Report{}, fmt.Errorf("at most eight parser profiles")
	}
	results := make([]differential.Result, 0, len(profiles))
	for _, profile := range profiles {
		if e := ctx.Err(); e != nil {
			return differential.Report{}, e
		}
		var result differential.Result
		switch protocol {
		case "HTTP":
			result = httpengine.Analyze(input, profile)
		case "DNS":
			result = dnsengine.Analyze(input, profile, transport)
		case "TLS":
			result = tlsInterpret(input, profile)
		case "QUIC":
			v := quicengine.Analyze(input, profile)
			result = differential.NewResult("QUIC", profile, "MedoDPI QUICv1 Initial engine", len(input))
			result.Fields = map[string]any{"Analysis": v}
			result.Normalized = map[string]any{"Authenticated": v.Authenticated, "Accepted": v.Accepted, "Crypto": v.Crypto, "Handshakes": v.Handshakes}
			result.Complete = v.Complete
			result.Unconsumed = 0
			result.Warnings = v.Warnings
			for _, e := range v.Errors {
				result.Error(0, e)
			}
			for _, h := range v.Headers {
				result.Boundaries = append(result.Boundaries, differential.Boundary{Kind: h.Type, Start: h.Offset, End: h.Offset + h.Length})
			}
		case "RECOGNITION":
			result = recognizer.Analyze(input, profile)
		case "IP", "IPV6", "UDP":
			result = networkengine.Analyze(input, protocol, profile)
		case "HTTP-STREAM":
			result = tcpStreamInterpret(input, profile, true)
		case "TCP-URG", "TCP-SYN-DATA", "TCP-MSS":
			result = analyzeTCPResearch(input, protocol, profile)
		case "TCP":
			if profile != "shared-observer" {
				result = tcpStreamInterpret(input, profile, false)
				break
			}
			result = differential.NewResult("TCP", profile, "MedoDPI shared TCP engine", len(input))
			if profile != "shared-observer" {
				result.Error(0, "unknown TCP observer profile")
				break
			}
			v, e := tcpanalysis.AnalyzePCAP(input)
			if e != nil {
				result.Error(0, e.Error())
			} else {
				result.Fields = map[string]any{"Analysis": v}
				result.Normalized = result.Fields
				checkTCPPackets(&result, v)
				result.Finish(len(input), len(input))
				for _, f := range v.Flows {
					for _, stream := range f.Stream("first") {
						if stream.Gaps > 0 || stream.Truncated {
							result.Complete = false
							result.Warnings = append(result.Warnings, "TCP stream has capture gaps or retention limits")
						}
					}
				}
			}
		default:
			return differential.Report{}, fmt.Errorf("unsupported protocol %s", protocol)
		}
		results = append(results, result)
	}
	return differential.Compare(input, results...), nil
}
func (m *Manager) runAdvanced(ctx context.Context, c Config, desc Method) (*Result, error) {
	if e := validateAdvanced(c); e != nil {
		return nil, e
	}
	if c.Execution == "" || c.Execution == "simulation" {
		c.Execution = "offline"
	}
	timeout := c.TimeoutMS
	if timeout == 0 {
		timeout = 15000
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	r := &Result{ID: capture.ID(), Method: c.Method, Name: desc.Name, Type: desc.Type, Execution: "OFFLINE_ANALYSIS", Environment: "OFFLINE", ObservationMode: "VPN_UNKNOWN", Platform: runtime.GOOS + "/" + runtime.GOARCH, Started: time.Now().UTC(), Config: c, Trials: []Trial{}, Files: []string{}, Artifacts: []Artifact{}, Stages: []Stage{}, Compatibility: CheckCompatibility(c.Method, c.Execution), Profile: c.Profile, Evidence: "Original input and named parser interpretations are preserved. No endpoint acceptance, field measurement or current censorship resistance is inferred from generated artifacts."}
	if c.Execution == "local-endpoint" || c.Execution == "live-endpoint" {
		r.Execution = "LOCAL_ENDPOINT"
		r.Environment = "DISPOSABLE_LOOPBACK_ENDPOINT"
		r.ObservationMode = "CONTROLLED_LAB"
		r.Evidence += " Endpoint results apply only to the disposable local implementation and version shown."
		if c.Execution == "live-endpoint" {
			r.Execution = "LIVE_ACTIVE"
			r.Environment = "CONTROLLED_LINUX_TCP_ENDPOINT"
			r.Evidence += " Live method traffic was exercised against an application-owned controlled endpoint; no public-network or censorship effectiveness is measured."
		}
	}
	if m.PathContext != nil {
		r.PathContext = m.PathContext()
	}
	stage := func(name, state, detail string) {
		m.Mu.Lock()
		m.Stage = name + "/" + state
		m.Mu.Unlock()
		r.Stages = append(r.Stages, Stage{Name: name, State: state, Detail: detail, At: time.Now().UTC()})
	}
	stage("dependencies", "READY", r.Compatibility.Evidence)
	a, e := makeAdvancedArtifacts(c)
	if e != nil {
		return nil, e
	}
	profiles := advancedProfiles(c, a.Protocol)
	if c.Method == 47 && len(c.ParserProfiles) == 0 {
		profiles = []string{"first-arrival", "last-arrival"}
	}
	baseline, e := AnalyzeProtocol(ctx, a.Protocol, a.Baseline, profiles, c.Transport)
	if e != nil {
		return nil, e
	}
	r.BaselineAnalysis = baseline
	stage("baseline", "ANALYZED", "Baseline artifact interpreted by the same selected profiles")
	comparison, e := AnalyzeProtocol(ctx, a.Protocol, a.Input, profiles, c.Transport)
	if e != nil {
		return nil, e
	}
	r.Comparison = comparison
	r.Analysis = comparison.Results
	if a.Observe != nil {
		r.MethodObservations = a.Observe(comparison)
	}
	r.Classification = "INPUT_GENERATED"
	if len(comparison.Differences) > 0 {
		r.Classification = "PARSER_DIFFERENCE_DETECTED"
	}
	r.Outcome = r.Classification
	stage("candidate", "ANALYZED", fmt.Sprintf("%d exact parser comparison differences", len(comparison.Differences)))
	for i := 0; i < c.Trials; i++ {
		if ctx.Err() != nil {
			r.Outcome = "CANCELLED"
			r.Classification = "INCONCLUSIVE"
			break
		}
		m.Mu.Lock()
		m.TrialNumber = i + 1
		m.Stage = "TRIAL"
		m.Mu.Unlock()
		started := time.Now()
		trial := Trial{Number: i + 1, Outcome: r.Outcome, Diverged: len(comparison.Differences) > 0}
		if c.Execution == "local-endpoint" || c.Execution == "live-endpoint" {
			b, endpoint, err := runLocalEndpoint(ctx, c, a)
			if c.Lifecycle != nil {
				if finishErr := c.Lifecycle.Finish(ctx, endpoint, err); finishErr != nil {
					err = finishErr
				}
			}
			trial.BaselineEndpoint = b
			trial.Endpoint = endpoint
			if err != nil {
				trial.Outcome = "INCONCLUSIVE"
				r.Error = err.Error()
				if endpoint != nil {
					endpoint.Error = err.Error()
				}
			} else if b == nil || !b.ApplicationSucceeded {
				trial.Outcome = "BASELINE_FAILED"
			} else {
				trial.Outcome = endpoint.Outcome
			}
			r.BaselineEndpoint = b
			r.Endpoint = endpoint
			r.Outcome = trial.Outcome
			r.Classification = trial.Outcome
			if err != nil && c.Lifecycle != nil {
				trial.DurationMS = float64(time.Since(started).Microseconds()) / 1000
				r.Trials = append(r.Trials, trial)
				break
			}
		} else {
			repeated, err := AnalyzeProtocol(ctx, a.Protocol, a.Input, profiles, c.Transport)
			if err != nil {
				r.Outcome = "CANCELLED"
				r.Classification = "INCONCLUSIVE"
				break
			}
			trial.Diverged = len(repeated.Differences) > 0
		}
		trial.DurationMS = float64(time.Since(started).Microseconds()) / 1000
		r.Trials = append(r.Trials, trial)
	}
	dir := filepath.Join(m.Root, "experiments", fmt.Sprintf("method%02d", c.Method), r.ID)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	stored := false
	defer func() {
		if !stored {
			_ = os.RemoveAll(dir)
		}
	}()
	save := func(name, media, coverage string, b []byte) error {
		if e := os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			return e
		}
		hash := sha256.Sum256(b)
		r.Files = append(r.Files, name)
		r.Artifacts = append(r.Artifacts, Artifact{ID: capture.ID(), Name: name, SHA256: hex.EncodeToString(hash[:]), MediaType: media, Coverage: coverage, Bytes: int64(len(b))})
		return nil
	}
	for _, v := range []struct {
		name string
		data []byte
	}{{"baseline.bin", a.Baseline}, {"input.bin", a.Input}} {
		if e = save(v.name, "application/octet-stream", "Generated protocol input; not a wire capture", v.data); e != nil {
			return nil, e
		}
	}
	for _, v := range []struct {
		name   string
		frames []Fixture
	}{{"baseline.pcap", a.BaselineFrames}, {"experiment.pcap", a.CandidateFrames}} {
		if len(v.frames) > 0 {
			b, e := fixturesPCAP(v.frames)
			if e != nil {
				return nil, e
			}
			if e = save(v.name, "application/vnd.tcpdump.pcap", "Synthetic packet fixture; no endpoint delivery is inferred", b); e != nil {
				return nil, e
			}
		}
	}
	reportJSON, e := json.MarshalIndent(comparison, "", "  ")
	if e != nil {
		return nil, e
	}
	if e = save("analysis.json", "application/json", "Parser comparison of the preserved input", reportJSON); e != nil {
		return nil, e
	}
	for i := range r.Trials {
		for _, item := range []struct {
			label    string
			endpoint *EndpointObservation
		}{{"baseline", r.Trials[i].BaselineEndpoint}, {"candidate", r.Trials[i].Endpoint}} {
			if item.endpoint == nil {
				continue
			}
			wire := item.endpoint.WireInput
			if len(wire) == 0 && a.Protocol != "TLS" {
				if item.label == "baseline" {
					wire = a.Baseline
				} else {
					wire = a.Input
				}
				item.endpoint.WireInputSHA256 = hashBytes(wire)
			}
			if len(wire) > 0 {
				if e = save(fmt.Sprintf("trial-%03d-%s-sent.bin", i+1, item.label), "application/octet-stream", "Actual bytes written by the disposable loopback test client; not a wire capture", wire); e != nil {
					return nil, e
				}
			}
			if len(item.endpoint.WireResponse) > 0 {
				if e = save(fmt.Sprintf("trial-%03d-%s-response.bin", i+1, item.label), "application/octet-stream", "Actual response bytes received from the disposable loopback endpoint", item.endpoint.WireResponse); e != nil {
					return nil, e
				}
			}
		}
	}
	if c.Lifecycle != nil {
		r.Live = c.Lifecycle.Report()
	}
	r.Ended = time.Now().UTC()
	r.Assessment = assessAdvanced(baseline, comparison, r.BaselineEndpoint, r.Endpoint, ctx.Err() != nil)
	stage("storage", "WRITING", "Writing input, baseline, analysis, hashes and per-trial observations")
	if e = m.persistResult(ctx, r, storage.Record{Kind: "parser_comparison", ID: r.ID, Body: ComparisonRecord{ID: r.ID, Created: r.Ended, Report: comparison, ExperimentID: r.ID, Artifact: Artifact{ID: r.ID, Name: "input.bin", SHA256: comparison.ArtifactSHA256, MediaType: "application/octet-stream", Coverage: "Original experiment candidate input", Bytes: int64(len(a.Input))}}}); e != nil {
		return nil, e
	}
	stored = true
	m.Mu.Lock()
	m.Latest = r
	m.Mu.Unlock()
	return r, nil
}
