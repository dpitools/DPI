package experiment

import (
	"context"
	"encoding/hex"
	"fmt"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/recognizer"
	"medodpi/internal/protocol/tcpanalysis"
	"medodpi/internal/tcp"
	"strings"
	"time"

	"github.com/google/gopacket/layers"
)

type CompositeComponent struct {
	Method      int
	Config      Config
	Comparison  differential.Report
	Observation any
}
type CompositeScenario struct {
	Name              string
	Config            Config
	Components        []CompositeComponent
	Combined          *ScenarioReport
	Outcome, Endpoint string
}

// AnalyzeTCPIPComposite invokes the original builders and passive response
// engine. Every component retains its own comparison; no component PASS can
// establish application delivery for the composite.
func AnalyzeTCPIPComposite(ctx context.Context, c Config) (CompositeScenario, error) {
	c = defaults(c)
	r := CompositeScenario{Name: "TCP checksum, overlap and closure differential", Config: c, Components: []CompositeComponent{}, Outcome: "OFFLINE_OBSERVATIONS_ONLY", Endpoint: "NOT_MEASURED"}
	combined := []Fixture{}
	for _, id := range []int{3, 6, 35} {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		cfg := c
		cfg.Method = id
		cfg.Variant = 0
		var frames []Fixture
		var err error
		if id == 35 {
			a, e := method35(cfg)
			err = e
			if len(a.CandidateFrames) > 4 {
				frames = a.CandidateFrames[4:]
			}
		} else {
			frames, err = Build(cfg)
		}
		if err != nil {
			return r, err
		}
		baseline, err := Baseline(cfg)
		if err != nil {
			return r, err
		}
		scenario, err := AnalyzeScenario(cfg, baseline, frames)
		if err != nil {
			return r, err
		}
		b, err := fixturesPCAP(scenario.Frames)
		if err != nil {
			return r, err
		}
		comparison, err := AnalyzeProtocol(ctx, "TCP", b, []string{"shared-observer"}, "")
		if err != nil {
			return r, err
		}
		r.Components = append(r.Components, CompositeComponent{Method: id, Config: cfg, Comparison: comparison, Observation: scenario})
		combined = append(combined, frames...)
	}
	c.Method = 6
	baseline, err := Baseline(c)
	if err != nil {
		return r, err
	}
	r.Combined, err = AnalyzeScenario(c, baseline, combined)
	return r, err
}

type ScenarioStep struct {
	Packet                            int
	Phase, Source, Destination, Flags string
	Seq, Ack                          uint32
	Before, After                     []string
	WindowCheck, TimestampCheck       string
	Notes                             []string
}
type ScenarioReport struct {
	Evidence           string
	Steps              []ScenarioStep
	TCP                tcpanalysis.Report
	TLS                *packet.TLSReport `json:",omitempty"`
	Recognition        any               `json:",omitempty"`
	Frames             []Fixture         `json:"-"`
	ObserverHypotheses any               `json:",omitempty"`
	IntegrityModel     Model
}

var scenarioObservers = map[int]func(Config, *ScenarioReport) any{}

// AnalyzeScenario schedules the original workbook events around a genuine
// baseline handshake, using the same TCP observer as passive capture. It does
// not fabricate a kernel response or an induced RST. Window/timestamp checks
// are explicitly against the configured model, never a claimed live TCB.
func AnalyzeScenario(c Config, baseline, candidate []Fixture) (*ScenarioReport, error) {
	if len(baseline) != 4 {
		return nil, fmt.Errorf("scenario requires a complete four-packet baseline")
	}
	r := &ScenarioReport{Evidence: "Scheduled synthetic trace and shared passive TCP observer. Configured sequence/window checks are model hypotheses. ACK, challenge-ACK, induced RST and actual application delivery are unmeasured.", Steps: []ScenarioStep{}}
	type event struct {
		phase string
		frame Fixture
	}
	events := []event{}
	add := func(phase string, frames []Fixture) {
		for _, frame := range frames {
			events = append(events, event{phase, frame})
		}
	}
	switch {
	case c.Method == 7:
		add("genuine handshake", baseline[:3])
		add("TLS record-boundary experiment", candidate)
	case c.Method == 8 || c.Method == 21:
		add("pre-handshake insertion", candidate)
		add("baseline handshake and request", baseline)
	case c.Method == 11:
		add("pre-handshake reversal hypothesis", candidate[:1])
		add("genuine handshake", baseline[:3])
		add("post-handshake reset insertion", candidate[1:])
		add("ordinary request", baseline[3:])
	case c.Method >= 13 && c.Method <= 19 || c.Method == 23:
		add("client SYN", baseline[:1])
		add("server response transformation", candidate)
		add("control client ACK and request (not a measured response)", baseline[2:])
	case c.Method == 22:
		add("SYN and SYN/ACK", baseline[:2])
		add("handshake ACK repetitions", candidate)
		add("ordinary request", baseline[3:])
	default:
		add("genuine handshake", baseline[:3])
		add("post-handshake insertion", candidate)
		add("ordinary request control", baseline[3:])
	}
	tracker := flow.New()
	states := func() []string {
		out := []string{}
		for _, f := range tracker.List() {
			out = append(out, fmt.Sprintf("%s %s -> %s: %s", f.ID, f.Client, f.Server, f.State))
		}
		return out
	}
	for i, event := range events {
		frame := event.frame
		frame.Info.Timestamp = time.Unix(1700000000, int64(i)*1000000).UTC()
		r.Frames = append(r.Frames, frame)
		p := packet.Decode(frame.Bytes, frame.Info, layers.LinkTypeEthernet, uint64(i+1))
		step := ScenarioStep{Packet: i + 1, Phase: event.phase, Source: p.Source, Destination: p.Destination, Flags: p.Flags, Seq: p.Seq, Ack: p.Ack, Before: states(), Notes: []string{}, WindowCheck: "UNAVAILABLE_WITHOUT_RECEIVE_STATE", TimestampCheck: "TIMESTAMPS_NOT_NEGOTIATED"}
		if !strings.Contains(p.Flags, "S") && len(tracker.List()) > 0 {
			for _, f := range tracker.List() {
				if !f.Handshake {
					continue
				}
				direction := 0
				if p.Source == "10.10.2.2" {
					direction = 1
				}
				peer := f.Directions[1-direction]
				if peer.EffectiveWindow != nil {
					step.WindowCheck = "OUTSIDE_OBSERVED_WINDOW"
					if tcp.Acceptable(p.Seq, tcp.Next(0, p.PayloadLength, false, strings.Contains(p.Flags, "F")), peer.Ack, *peer.EffectiveWindow) {
						step.WindowCheck = "INSIDE_OBSERVED_WINDOW"
					}
				}
				if f.Directions[0].TimestampOffered && f.Directions[1].TimestampOffered {
					step.TimestampCheck = "MISSING_TIMESTAMP"
					if p.TSval != nil {
						step.TimestampCheck = "FRESH_OR_EQUAL"
						if recent := f.Directions[direction].TSRecent; recent != nil {
							if *p.TSval-*recent == 1<<31 {
								step.TimestampCheck = "AMBIGUOUS_SERIAL_DISTANCE"
							} else if tcp.Stale(*p.TSval, *recent) {
								step.TimestampCheck = "OLDER_THAN_REFERENCE"
							}
						}
					}
				}
			}
		}
		tracker.Add(p)
		step.After = states()
		step.Notes = append(step.Notes, p.Analysis...)
		r.Steps = append(r.Steps, step)
	}
	input, err := fixturesPCAP(r.Frames)
	if err != nil {
		return nil, err
	}
	r.TCP, err = tcpanalysis.AnalyzePCAP(input)
	if c.Method == 7 {
		// Reconstruct before parsing; the fixture's record boundaries are not
		// TCP packet boundaries and a tiny prefix is not a complete handshake.
		for _, f := range tracker.List() {
			for _, stream := range f.Stream("first") {
				if stream.Bytes > 0 && stream.Gaps == 0 && !stream.Truncated {
					wire, decodeErr := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
					if decodeErr != nil {
						return nil, decodeErr
					}
					parsed := packet.AnalyzeTLS(wire, 0)
					r.TLS = &parsed
				}
			}
		}
	}
	if c.Method == 20 {
		r.Recognition = recognizer.Analyze(method20(c)[0].Payload, "staged")
	}
	r.IntegrityModel = Simulate(r.Frames, "strict")
	if observe := scenarioObservers[c.Method]; observe != nil {
		r.ObserverHypotheses = observe(c, r)
	}
	return r, err
}
