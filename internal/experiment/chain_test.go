package experiment

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"testing"
	"time"

	"medodpi/internal/storage"
)

func TestChainPreservesOrderDuplicatesAndExplainsMixedPhaseExample(t *testing.T) {
	check, err := CheckChain([]ChainStep{{3, 0}, {3, 0}, {18, 0}, {21, 0}, {25, 0}})
	if err != nil || check.ExecutionAvailable || len(check.Steps) != 5 || check.Steps[0].Method != 3 || check.Steps[1].Method != 3 || len(check.Reasons) < 5 {
		t.Fatalf("mixed-phase chain incorrectly accepted or deduplicated: %+v %v", check, err)
	}
	for _, steps := range [][]ChainStep{nil, {{7, 0}}, {{999, 0}, {7, 0}}, {{7, 99}, {7, 0}}, make([]ChainStep, 17)} {
		if _, err := CheckChain(steps); err == nil {
			t.Fatalf("invalid chain accepted: %+v", steps)
		}
	}
}

type browserChainDispatch struct {
	LiveLifecycle
	called bool
}

func (b *browserChainDispatch) RunBrowser(_ context.Context, c Config, _ Method) (*Result, error) {
	b.called = true
	return &Result{Execution: "BROWSER_CHAIN_DISPATCH", Config: c}, nil
}

func TestBrowserChainUsesBrowserLifecycleInsteadOfLocalEndpoint(t *testing.T) {
	lifecycle := &browserChainDispatch{}
	c := Config{Method: 37, Variant: 2, Trials: 1, Execution: "live", Confirmed: true, TimeoutMS: 300000,
		Chain: []ChainStep{{39, 0}, {38, 1}}, Browser: &BrowserConfig{Browser: "manual", Authorized: true}, Lifecycle: lifecycle}
	manager := NewManager(t.TempDir(), nil)
	defer manager.Close()
	r, err := manager.RunContext(context.Background(), c)
	if err != nil || !lifecycle.called || r.Execution != "BROWSER_CHAIN_DISPATCH" {
		t.Fatalf("chain did not use browser lifecycle: %+v %v", r, err)
	}
	c.Browser.Baseline = true
	if _, err := Validate(c); err == nil {
		t.Fatal("baseline cannot contain active chain steps")
	}
}

func TestComposeTLSChainPreservesTranscriptBoundariesAndStepHashLinks(t *testing.T) {
	hello := ClientHelloFixture(nil)
	original := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	steps := []ChainStep{{7, 4}, {7, 4}, {38, 1}, {39, 0}, {37, 3}}
	wire, observations, err := ComposeTLSChain(steps, original)
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != len(steps) || observations[1].Changed {
		t.Fatalf("duplicate not retained as unchanged: %+v", observations)
	}
	previous := hashBytes(original)
	for i, observation := range observations {
		if observation.Index != i+1 || observation.Method != steps[i].Method || observation.InputSHA256 != previous {
			t.Fatal("step identity/order or hash link broken")
		}
		previous = observation.OutputSHA256
	}
	if previous != hashBytes(wire) {
		t.Fatal("final wire hash differs")
	}
	if err := ValidateTLSChain(steps, original, wire); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 1, 4, 5, len(wire) - 1} {
		changed := append([]byte(nil), wire...)
		changed[offset] ^= 1
		if ValidateTLSChain(steps, original, changed) == nil {
			t.Fatalf("composed wire tampering at %d accepted", offset)
		}
	}
	var transcript []byte
	for pos := 0; pos < len(wire); {
		n := int(binary.BigEndian.Uint16(wire[pos+3 : pos+5]))
		if n > 4 || wire[pos] != 22 || wire[pos+1] != 3 || wire[pos+2] != 3 {
			t.Fatal("earlier tiny-record or version operation lost")
		}
		transcript = append(transcript, wire[pos+5:pos+5+n]...)
		pos += 5 + n
	}
	if !bytes.Equal(transcript, hello) {
		t.Fatal("authenticated handshake changed")
	}
	if !bytes.Equal(original[5:], hello) {
		t.Fatal("input was mutated")
	}
	for _, input := range [][]byte{nil, []byte("GET /"), original[:len(original)-1]} {
		if _, _, err := ComposeTLSChain(steps, input); err == nil {
			t.Fatal("incomplete input accepted")
		}
	}
}

func TestTLSChainIndependentValidatorPreservesVersionOrder(t *testing.T) {
	hello := ClientHelloFixture(nil)
	original := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	for _, steps := range [][]ChainStep{
		{{38, 0}, {7, 3}, {39, 0}}, {{7, 4}, {38, 0}, {7, 2}}, {{38, 2}, {38, 1}, {37, 3}}, {{39, 3}, {37, 2}},
	} {
		candidate, _, err := ComposeTLSChain(steps, original)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateTLSChain(steps, original, candidate); err != nil {
			t.Fatalf("valid composition rejected: %v %v", steps, err)
		}
	}
}

func TestChainManagerMeasuresOneCandidateLoopbackConnectionAndPersistsSteps(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	manager := NewManager(t.TempDir(), store)
	defer manager.Close()
	config := Config{Method: 37, Variant: 2, Trials: 1, Execution: "local-endpoint", Confirmed: true, Chain: []ChainStep{{7, 4}, {7, 4}, {38, 1}, {39, 0}}}
	r, err := manager.RunContext(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Assessment.ApplicationSucceeded || r.Chain == nil || len(r.Chain.Steps) != len(config.Chain) || r.BaselineEndpoint == nil || !r.BaselineEndpoint.ApplicationSucceeded {
		t.Fatalf("TLS chain failed: %+v endpoint=%+v", r, r.Endpoint)
	}
	for _, address := range []string{r.Chain.Client, r.Chain.Server} {
		host, _, err := net.SplitHostPort(address)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			t.Fatal("non-loopback or missing candidate tuple", address)
		}
	}
	if r.Chain.Client == r.Chain.Server || len(r.Trials) != 1 {
		t.Fatal("candidate connection or trial count invalid")
	}
	var restored Result
	raw, err := store.Get("experiment", r.ID)
	if err != nil || json.Unmarshal(raw, &restored) != nil || restored.Chain == nil || len(restored.Chain.Steps) != 4 {
		t.Fatal("chain evidence not persisted", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err = manager.RunContext(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	if r.Assessment.ApplicationSucceeded || r.Outcome != "CANCELLED" {
		t.Fatal("cancelled chain promoted to pass")
	}
}

func TestChainCannotEscapeThroughBrowserLiveOrCustomEndpointModes(t *testing.T) {
	valid := func() Config {
		return Config{Method: 37, Variant: 2, Trials: 1, Execution: "local-endpoint", Confirmed: true, Chain: []ChainStep{{7, 4}, {38, 1}}}
	}
	for _, mutate := range []func(*Config){
		func(c *Config) { c.Execution = "live" }, func(c *Config) { c.Execution = "offline" },
		func(c *Config) { c.Confirmed = false }, func(c *Config) { c.Trials = 2 },
		func(c *Config) { c.Browser = &BrowserConfig{Authorized: true} },
		func(c *Config) { c.LiveTarget = "198.51.100.1" }, func(c *Config) { c.Hostname = "other.test" },
		func(c *Config) { c.Method = 3 }, func(c *Config) { c.Chain[0] = ChainStep{3, 0} },
	} {
		c := valid()
		mutate(&c)
		if _, err := Validate(c); err == nil {
			t.Fatalf("chain configuration accepted: %+v", c)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = ctx
}
