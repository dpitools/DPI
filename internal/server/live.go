package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"medodpi/internal/storage"
)

func liveExecutionRequested(c experiment.Config) bool {
	return c.Execution == "live" || c.Execution == "live-endpoint"
}

// runExperiment is the only browser execution entry. Live requests cannot use
// the offline path or transmit until an owned endpoint and ready capture exist.
func (s *Server) runExperiment(ctx context.Context, c experiment.Config) (*experiment.Result, error) {
	if c.Browser != nil {
		return s.runBrowserExperiment(ctx, c)
	}
	if !liveExecutionRequested(c) {
		return s.Experiments.RunContext(ctx, c)
	}
	desc, err := experiment.MethodByID(c.Method)
	if err != nil {
		return nil, err
	}
	live := &experiment.LiveExecution{Status: "READY", Interface: c.LiveInterface, Target: c.LiveTarget, Protocol: desc.Protocol, NetworkMode: c.NetworkMode, Started: time.Now().UTC(), Outcome: experiment.LiveOutcome{Executed: "NOT_EXECUTED", Transmitted: "NOT_OBSERVED", Received: "NOT_MEASURED", Validated: "NOT_VALIDATED", ProtocolDesynchronization: "NOT_MEASURED"}}
	for _, name := range browserStages {
		live.Pipeline = append(live.Pipeline, experiment.PipelineStage{Name: name, State: "PENDING"})
	}
	blocked := func(status string, reasons ...string) (*experiment.Result, error) {
		live.Status = status
		live.Pipeline[0].State = "BLOCKED"
		live.Pipeline[0].Detail = strings.Join(reasons, "; ")
		live.MissingRequirements = append(live.MissingRequirements, reasons...)
		live.Errors = append(live.Errors, reasons...)
		live.Ended = time.Now().UTC()
		result := &experiment.Result{ID: capture.ID(), Method: c.Method, Name: desc.Name, Config: c, Execution: "LIVE_BLOCKED", Outcome: status, Classification: status, Started: live.Started, Ended: live.Ended, Live: live, Trials: []experiment.Trial{}, Files: []string{}, Error: strings.Join(reasons, "; "), Evidence: "Preflight failed; no method traffic was transmitted.", Assessment: experiment.Assessment{Outcome: status, Level: "PREFLIGHT", Detail: strings.Join(reasons, "; ")}}
		saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.Store.PutBatchContext(saveCtx, []storage.Record{{Kind: "experiment", ID: result.ID, Body: result}}); err != nil {
			return nil, err
		}
		return result, nil
	}
	if _, err := experiment.Validate(c); err != nil {
		return blocked("MISSING REQUIREMENTS", err.Error())
	}
	missing := experiment.LiveRequirements(c)
	if runtime.GOOS != "linux" {
		missing = append(missing, "Linux is required for live capture orchestration")
	}
	if !c.Confirmed || c.NetworkMode != "CONTROLLED_LAB" {
		missing = append(missing, "explicitly select and authorize the controlled laboratory profile")
	}
	if c.LiveInterface != "lo" {
		missing = append(missing, "select lo: available wire adapters use an application-owned loopback endpoint")
	}
	if c.LiveTarget != "" && c.LiveTarget != "127.0.0.1" {
		missing = append(missing, "available adapters require an application-owned 127.0.0.1 endpoint")
	}
	if c.LiveFilter != "" {
		missing = append(missing, "live filters are generated from the owned endpoint; custom filters are not accepted")
	}
	if len(missing) > 0 {
		return blocked("MISSING REQUIREMENTS", missing...)
	}
	compatibility, err := experiment.Validate(c)
	if err != nil {
		return blocked("MISSING REQUIREMENTS", err.Error())
	}
	if !compatibility.Available {
		return blocked("MISSING REQUIREMENTS", compatibility.Missing...)
	}
	if !s.captureMu.TryLock() {
		return blocked("MISSING REQUIREMENTS", "another capture operation is active")
	}
	defer s.captureMu.Unlock()
	if state := s.Capture.Status().State; state == "capturing" || state == "loading" {
		return blocked("MISSING REQUIREMENTS", "stop the current analyzer capture before starting a live experiment")
	}
	timeout := c.TimeoutMS
	if timeout == 0 {
		timeout = 30000
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	shutdown := context.AfterFunc(s.ctx, cancel)
	defer shutdown()
	session := &liveSession{server: s, config: c, report: live, correlation: capture.ID()}
	defer session.cleanup()
	c.Lifecycle = session
	result, runErr := s.Experiments.RunContext(runCtx, c)
	session.cleanup()
	if result == nil {
		result = &experiment.Result{ID: capture.ID(), Method: c.Method, Name: desc.Name, Config: c, Execution: "LIVE_ACTIVE", Started: live.Started, Trials: []experiment.Trial{}, Files: []string{}, Evidence: "Partial evidence retained from the attempted controlled live workflow."}
	}
	if runErr != nil {
		session.fail(runErr)
	}
	if runCtx.Err() != nil {
		session.fail(runCtx.Err())
	}
	result.Live = session.Report()
	result.Ended = live.Ended
	if live.Status != "COMPLETED" {
		result.Outcome = live.Status
		result.Classification = live.Status
		result.Error = strings.Join(live.Errors, "; ")
		result.Assessment.Outcome = live.Status
		result.Assessment.ApplicationSucceeded = false
		result.Assessment.Detail = result.Error
	}
	// The final persisted record includes capture failures, cancellation and PCAP
	// references. Do not leave history with the earlier endpoint-only record.
	saveCtx, saveCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer saveCancel()
	if err := s.Store.PutBatchContext(saveCtx, []storage.Record{{Kind: "experiment", ID: result.ID, Body: result}}); err != nil {
		return nil, err
	}
	if live.Status == "COMPLETED" {
		session.pipeline(7, "COMPLETED", "Actual report persisted and available through the authenticated GUI and JSON export")
		if err := s.Store.PutBatchContext(saveCtx, []storage.Record{{Kind: "experiment", ID: result.ID, Body: result}}); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// liveSession runs inside the experiment manager's cancellation boundary.
// It owns only captures that it successfully started; cleanup cannot stop an
// unrelated user capture after a failed Start.
type liveSession struct {
	server                                         *Server
	config                                         experiment.Config
	report                                         *experiment.LiveExecution
	correlation, address, transport, phase, filter string
	active                                         bool
	baselinePackets                                uint64
	baselineFlows                                  []*flow.Flow
	failure                                        error
}

func (l *liveSession) stage(name, detail string) {
	l.report.Status = name
	l.report.ExecutionLog = append(l.report.ExecutionLog, name)
	l.report.Stages = append(l.report.Stages, experiment.Stage{Name: name, State: name, Detail: detail, At: time.Now().UTC()})
	l.server.Experiments.SetLiveStage(name)
}

func (l *liveSession) pipeline(index int, state, detail string) {
	if len(l.report.Pipeline) != 8 {
		return
	}
	v := &l.report.Pipeline[index]
	if state == "RUNNING" {
		v.Started = time.Now().UTC()
	}
	if state == "COMPLETED" || state == "FAILED" || state == "CANCELLED" {
		v.Ended = time.Now().UTC()
	}
	v.State = state
	v.Detail = detail
	l.server.Experiments.SetLivePipeline(l.report.Pipeline)
}
func (l *liveSession) fail(err error) {
	if err == nil {
		return
	}
	l.failure = err
	l.report.Errors = append(l.report.Errors, err.Error())
	l.stage("FAILED", err.Error())
	for i := range l.report.Pipeline {
		if l.report.Pipeline[i].State == "RUNNING" {
			l.pipeline(i, "FAILED", err.Error())
		}
	}
}
func ownedEndpoint(address, transport string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", fmt.Errorf("invalid owned endpoint: %w", err)
	}
	ip := net.ParseIP(host)
	n, e := strconv.Atoi(port)
	if ip == nil || !ip.Equal(net.IPv4(127, 0, 0, 1)) || e != nil || n < 1 || n > 65535 || (transport != "tcp" && transport != "udp") {
		return "", fmt.Errorf("endpoint must be the exact owned IPv4 loopback socket")
	}
	return fmt.Sprintf("%s and host 127.0.0.1 and port %d", transport, n), nil
}
func (l *liveSession) Begin(ctx context.Context, address, transport string, candidate bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if l.active {
		return fmt.Errorf("previous live capture has not finished")
	}
	filter, err := ownedEndpoint(address, transport)
	if err != nil {
		return err
	}
	if candidate && (len(l.report.Plans) == 0 || !l.report.Plans[len(l.report.Plans)-1].Validated) {
		return fmt.Errorf("candidate transmission requires independent plan approval")
	}
	if candidate {
		plan := l.report.Plans[len(l.report.Plans)-1]
		plan.CandidateTarget = address
		plan.Transport = transport
		if err := experiment.ValidateLivePlan(plan); err != nil {
			return err
		}
		l.report.Plans[len(l.report.Plans)-1] = plan
		l.report.Plan = plan
		l.server.Experiments.SetLivePlan(plan)
	}
	l.address, l.transport, l.filter = address, transport, filter
	l.phase = "original"
	if candidate {
		l.phase = "result"
	}
	l.report.Target = address
	l.report.Filter = filter
	if err := l.server.Capture.SetContext("live", l.correlation, ""); err != nil {
		return err
	}
	duration := 30
	if deadline, ok := ctx.Deadline(); ok {
		duration = max(1, int(time.Until(deadline).Seconds())+1)
	}
	if err := l.server.Capture.Start(capture.Config{Interface: l.config.LiveInterface, Filter: filter, Snaplen: 65535, BufferMB: 16, Duration: duration, PacketLimit: 12000}); err != nil {
		return fmt.Errorf("LIVE_CAPTURE_UNAVAILABLE: %w", err)
	}
	l.active = true
	readyCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := l.server.Capture.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("LIVE_CAPTURE_NOT_READY: %w", err)
	}
	l.stage("CAPTURING", "Capture backend is ready with an exact owned endpoint filter")
	if !candidate {
		l.pipeline(0, "RUNNING", "Capturing actual baseline traffic before method calculation")
	}
	if candidate {
		l.pipeline(4, "RUNNING", "Executing the registered method with a validated plan")
		l.stage("EXECUTING", "Method-specific client may now transmit the validated candidate")
	}
	return nil
}
func (l *liveSession) BeforeCandidate(ctx context.Context, baseline *experiment.EndpointObservation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := l.stopCapture(ctx); err != nil {
		return err
	}
	l.stage("ANALYZING", "Analyzing the actual baseline capture and endpoint response")
	l.pipeline(0, "COMPLETED", "Actual original packets and flow state retained")
	l.pipeline(1, "RUNNING", "Analyzing captured baseline and endpoint response")
	if baseline == nil || !baseline.ApplicationSucceeded {
		return fmt.Errorf("baseline application control did not complete; candidate was not transmitted")
	}
	if l.baselinePackets == 0 {
		return fmt.Errorf("no baseline packets captured; candidate was not transmitted")
	}
	l.stage("PREPARING TEST", "Deriving the selected method plan from captured baseline flow state")
	l.pipeline(1, "COMPLETED", "Baseline application exchange and captured flow verified")
	l.pipeline(2, "RUNNING", "Calculating the method plan using captured input state")
	plan, err := experiment.BuildLivePlan(l.config)
	if err != nil {
		return err
	}
	plan.Target = l.address
	plan.Transport = l.transport
	plan.BaselinePackets = l.baselinePackets
	plan.InitialConnectionState = l.baselineFlows
	plan.BaselineAccepted = baseline.ApplicationSucceeded
	// This adapter opens a new candidate connection (except QUIC migration).
	// Baseline TCP sequence numbers are observations, never injection inputs.
	plan.Parameters["ConnectionPolicy"] = "Fresh candidate connection; kernel owns sequence numbers, ACKs and negotiated options"
	if l.config.Method == 42 {
		plan.Parameters["ConnectionPolicy"] = "Same authenticated QUIC connection; transport validates the alternate path"
	}
	if missing := experiment.LiveRequirements(l.config); len(missing) > 0 {
		return fmt.Errorf("missing method prerequisites: %s", strings.Join(missing, "; "))
	}
	l.pipeline(2, "COMPLETED", "Registered method execution plan calculated")
	l.pipeline(3, "RUNNING", "Independent method and capture validation")
	if err := experiment.ValidateLivePlan(plan); err != nil {
		return fmt.Errorf("independent plan validation: %w", err)
	}
	plan.Validated = true
	l.pipeline(3, "COMPLETED", "Plan passed independent validation before candidate transmission")
	l.report.Plans = append(l.report.Plans, plan)
	l.report.Plan = plan
	l.server.Experiments.SetLivePlan(plan)
	return nil
}
func (l *liveSession) stopCapture(ctx context.Context) error {
	if !l.active {
		return nil
	}
	// Allow the capture process to drain traffic already produced by the client.
	// These are real backend counters, never a synthetic timer-based packet count.
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	// libpcap's Linux ring may retain a short burst until its block timeout.
	// A stable handshake counter for 80 ms does not mean later candidate packets
	// have drained. Keep the capture open for one backend timeout before judging
	// it idle; counters remain exclusively backend observations.
	drainStarted := time.Now()
	deadline := time.NewTimer(1500 * time.Millisecond)
	defer deadline.Stop()
	previous := l.server.Capture.Status().Packets
	stable := 0
drain:
	for {
		select {
		case <-ctx.Done():
			break drain
		case <-deadline.C:
			break drain
		case <-ticker.C:
			n := l.server.Capture.Status().Packets
			if n == previous && n > 0 {
				stable++
			} else {
				stable = 0
			}
			previous = n
			if stable >= 4 && time.Since(drainStarted) >= 1100*time.Millisecond {
				break drain
			}
		}
	}
	l.server.Capture.Stop()
	l.active = false
	stats := l.server.Capture.Status()
	flows := l.server.Capture.Flows()
	observation := experiment.LiveCapture{Phase: l.phase, FileID: stats.FileID, Address: l.address, Transport: l.transport, Filter: l.filter, Packets: stats.Packets, Bytes: stats.Bytes, Started: stats.Started, Ended: time.Now().UTC(), Flows: flows, Error: stats.Error}
	if file, ok := l.server.Capture.File(stats.FileID); ok {
		observation.FileName = file.Name
		l.report.CaptureFileName = file.Name
		f, err := os.Open(file.Path)
		if err != nil {
			return fmt.Errorf("hash capture evidence: %w", err)
		}
		h := sha256.New()
		_, hashErr := io.Copy(h, f)
		closeErr := f.Close()
		if hashErr != nil {
			return hashErr
		}
		if closeErr != nil {
			return closeErr
		}
		observation.SHA256 = hex.EncodeToString(h.Sum(nil))
	}
	packets := []*packet.Packet{}
	for offset := 0; offset < stats.Retained; offset += 2000 {
		rows, _, err := l.server.Capture.Packets("", 0, offset, 2000)
		if err != nil {
			return err
		}
		packets = append(packets, rows...)
	}
	l.report.PacketsProcessed += uint64(len(packets))
	observation.PacketDetails = packets[:min(256, len(packets))]
	observation.PacketDetailsTruncated = len(packets) > 256
	observation.ProtocolAnalysis = experiment.AnalyzeLivePackets(l.config, packets, flows)
	l.report.Captures = append(l.report.Captures, observation)
	l.report.CaptureFileID = stats.FileID
	l.report.CapturePackets += stats.Packets
	l.report.CaptureBytes += stats.Bytes
	l.report.CaptureCoverage = "Separate original and result PCAPs from actual capture; owned endpoint socket filter. Client observation only; independent middlebox and server packet capture are not available."
	if l.phase == "original" {
		l.baselinePackets = stats.Packets
		l.baselineFlows = flows
		l.report.InputAnalysis = observation.ProtocolAnalysis
	} else {
		l.report.ResultAnalysis = observation.ProtocolAnalysis
	}
	if stats.Error != "" || stats.State == "error" || stats.StorageFailures > 0 {
		return fmt.Errorf("live capture failed: %s", stats.Error)
	}
	if stats.Packets == 0 {
		return fmt.Errorf("live %s capture contains no packets", l.phase)
	}
	if stats.DisplayEvicted > 0 || stats.PipelineDrops > 0 || stats.FlowEvictions > 0 {
		return fmt.Errorf("capture retention or processing limit reached; complete analysis is unavailable")
	}
	return nil
}
func (l *liveSession) Finish(ctx context.Context, endpoint *experiment.EndpointObservation, runErr error) error {
	if runErr == nil {
		l.pipeline(4, "COMPLETED", "Registered method adapter returned its actual execution observations")
	}
	if l.active {
		l.pipeline(5, "RUNNING", "Draining actual result packets")
		l.stage("CAPTURING RESULTS", "Draining actual backend packet observations")
	}
	captureErr := l.stopCapture(ctx)
	if runErr != nil {
		l.fail(runErr)
		return runErr
	}
	if captureErr != nil {
		l.fail(captureErr)
		return captureErr
	}
	if endpoint == nil {
		err := fmt.Errorf("method returned no endpoint observation")
		l.fail(err)
		return err
	}
	l.stage("ANALYZING RESULTS", "Comparing captured method operation separately from application response")
	l.pipeline(5, "COMPLETED", "Actual result PCAP and packet analysis retained")
	l.pipeline(6, "RUNNING", "Comparing operation-specific evidence independently of application success")
	l.report.EndpointResponse = endpoint
	l.report.Outcome.Executed = "EXECUTED"
	l.report.Outcome.Transmitted = "OBSERVED_AT_CLIENT"
	l.report.Outcome.Received = "INDEPENDENT_SERVER_CAPTURE_UNAVAILABLE"
	l.report.Outcome.Validated = "UNVALIDATED"
	if evidence, ok := l.report.ResultAnalysis.(experiment.LivePacketAnalysis); ok {
		evidence = experiment.ValidateLiveObservation(l.config, evidence, endpoint)
		l.report.ResultAnalysis = evidence
		if len(l.report.Captures) > 0 {
			l.report.Captures[len(l.report.Captures)-1].ProtocolAnalysis = evidence
		}
		if evidence.OperationObserved {
			l.report.Outcome.Validated = "METHOD_OPERATION_OBSERVED"
		}
	}
	l.report.Outcome.Detail = "Application outcome: " + endpoint.Outcome + ". Client capture does not establish middlebox acceptance or protocol desynchronization."
	l.pipeline(6, "COMPLETED", "Operation evidence and endpoint outcome assessed separately")
	return nil
}
func (l *liveSession) Report() *experiment.LiveExecution {
	if l.failure == nil && len(l.report.Plans) > 0 && !l.active {
		if l.report.Status != "COMPLETED" {
			l.stage("COMPLETED", "Capture and result analysis finished; validation outcomes are reported separately")
		}
		if len(l.report.Pipeline) == 8 && l.report.Pipeline[7].State != "COMPLETED" {
			l.pipeline(7, "RUNNING", "Persisting structured evidence for GUI and JSON export")
		}
	}
	if l.failure == nil && len(l.report.Plans) == 0 {
		l.report.Status = "FAILED"
	}
	l.report.Ended = time.Now().UTC()
	return l.report
}
func (l *liveSession) cleanup() {
	if l.active {
		if err := l.stopCapture(context.Background()); err != nil {
			l.fail(err)
		}
	}
}

func (l *liveSession) ObserveTCP(ctx context.Context, client, server string) (*flow.Flow, error) {
	if !l.active || l.phase != "result" || server != l.address {
		return nil, fmt.Errorf("candidate TCP observation requires the active owned result capture")
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		for _, f := range l.server.Capture.Flows() {
			if f.Client == "["+targetHost(client)+"]:"+targetPort(client) && f.Server == "["+targetHost(server)+"]:"+targetPort(server) && f.Handshake && f.State == "ESTABLISHED" {
				return f.Snapshot(), nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, fmt.Errorf("candidate handshake was not captured; no raw packets transmitted")
		case <-ticker.C:
		}
	}
}

func (l *liveSession) ApproveTCP(ctx context.Context, plan experiment.RawTCPPlan) error {
	if plan.Method != l.config.Method || plan.Variant != l.config.Variant || plan.Server != l.address || len(l.report.Plans) == 0 {
		return fmt.Errorf("raw plan does not match active selected method and endpoint")
	}
	state, err := l.ObserveTCP(ctx, plan.Client, plan.Server)
	if err != nil {
		return err
	}
	// Recompute against the latest capture snapshot. A plan from a previous
	// connection or from a now-advanced sender state cannot authorize injection.
	current := plan
	current.State = state
	if err := experiment.ValidateRawTCPPlan(current, time.Now()); err != nil {
		return err
	}
	if err := experiment.ValidateRawTCPPlan(plan, time.Now()); err != nil {
		return err
	}
	l.stage("ANALYZING", "Captured the fresh candidate connection handshake and negotiated state")
	l.stage("PREPARING TEST", "Independently validated exact serialized TCP packets against current candidate state")
	approved := &l.report.Plans[len(l.report.Plans)-1]
	approved.Parameters["RawTCPPlan"] = plan
	approved.Parameters["ConnectionPolicy"] = "Raw operation uses freshly captured candidate state; baseline sequence numbers are never reused"
	l.report.Plan = *approved
	l.server.Experiments.SetLivePlan(*approved)
	l.stage("EXECUTING", "Current candidate packet plan approved for the owned loopback connection")
	return nil
}

func targetPort(address string) string {
	_, port, _ := net.SplitHostPort(address)
	return port
}

func targetHost(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ""
	}
	return host
}
