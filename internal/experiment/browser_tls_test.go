package experiment

import (
	"bytes"
	"testing"
)

func TestBrowserTLSPlansPreserveActualHandshakeAndSelectedBoundaries(t *testing.T) {
	hello := ClientHelloFixture(nil)
	original := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	for _, id := range []int{37, 39} {
		for variant := 0; variant < 4; variant++ {
			c := Config{Method: id, Variant: variant}
			p, err := CalculateBrowserTLS(c, original)
			if id == 37 && variant == 0 {
				if err == nil {
					t.Fatal("TCP splitting misrepresented as record splitting")
				}
				continue
			}
			if err != nil {
				t.Fatalf("%d/%d: %v", id, variant, err)
			}
			if err = ValidateBrowserTLS(c, p); err != nil {
				t.Fatal(err)
			}
			if (id == 37 && variant == 2 || id == 39 && variant == 3) && !bytes.Equal(p.Candidate, original) {
				t.Fatal("control changed browser bytes")
			}
			if id == 37 && variant == 3 && (len(p.RecordLengths) != 2 || p.RecordLengths[0] != 1) {
				t.Fatal("one-byte FIRST record must not become thousands of one-byte records")
			}
			p.Candidate[len(p.Candidate)-1] ^= 1
			if ValidateBrowserTLS(c, p) == nil {
				t.Fatal("modified handshake accepted")
			}
		}
	}
}

func TestBrowserTLSRejectsIncompleteAndUnrelatedProtocolInput(t *testing.T) {
	for _, input := range [][]byte{nil, []byte("GET / HTTP/1.1\r\n\r\n"), {22, 3, 3, 0, 9, 1, 0, 0, 5}} {
		if _, err := CalculateBrowserTLS(Config{Method: 37, Variant: 1}, input); err == nil {
			t.Fatal("incomplete or unrelated input accepted")
		}
	}
}

func TestBrowserTinyRecordsUseCapturedHandshake(t *testing.T) {
	hello := ClientHelloFixture(nil)
	original := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	for variant := 0; variant <= 5; variant++ {
		c := Config{Method: 7, Variant: variant}
		p, err := CalculateBrowserTLS(c, original)
		if err != nil {
			t.Fatal(err)
		}
		if err = ValidateBrowserTLS(c, p); err != nil {
			t.Fatal(err)
		}
		width := max(1, variant)
		if len(p.RecordLengths) != (len(hello)+width-1)/width {
			t.Fatal("tiny records were replaced by a single split")
		}
		for i, n := range p.RecordLengths {
			if n != min(width, len(hello)-i*width) {
				t.Fatal("wrong tiny record payload")
			}
		}
		p.RecordLengths[0]++
		if ValidateBrowserTLS(c, p) == nil {
			t.Fatal("inaccurate record evidence accepted")
		}
	}
}

func TestBrowserValidatorRejectsIncorrectVersionRuleWithValidHashes(t *testing.T) {
	hello := ClientHelloFixture(nil)
	original := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	c := Config{Method: 38, Variant: 0}
	p, err := CalculateBrowserTLS(c, original)
	if err != nil {
		t.Fatal(err)
	}
	p.Candidate[2] = 3
	p.CandidateSHA256 = hashBytes(p.Candidate)
	if ValidateBrowserTLS(c, p) == nil {
		t.Fatal("valid transcript and digest hid an incorrect record-version operation")
	}
}

func TestBrowserObservationsRequireExplicitUnchangedTraffic(t *testing.T) {
	hello := ClientHelloFixture(nil)
	record := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	for _, id := range []int{12, 13} {
		c := Config{Method: id, Browser: &BrowserConfig{ObservationOnly: true}}
		plan, err := CalculateBrowserTLS(c, record)
		if err != nil || !bytes.Equal(plan.Candidate, record) || plan.Diagnostic || plan.Boundary != 0 || ValidateBrowserTLS(c, plan) != nil {
			t.Fatalf("method %d changed traffic: %v", id, err)
		}
		plan.Candidate[2] = 3
		plan.CandidateSHA256 = hashBytes(plan.Candidate)
		if ValidateBrowserTLS(c, plan) == nil {
			t.Fatalf("method %d accepted a changed record with a matching hash", id)
		}
		for _, invalid := range []Config{
			{Method: id}, {Method: id, Browser: &BrowserConfig{}}, {Method: id, Variant: 1, Browser: c.Browser},
			{Method: id, Browser: &BrowserConfig{ObservationOnly: true, Baseline: true}},
			{Method: id, Browser: c.Browser, Chain: []ChainStep{{Method: 37, Variant: 2}, {Method: 38, Variant: 1}}},
			{Method: 37, Variant: 2, Browser: c.Browser},
		} {
			if _, err := CalculateBrowserTLS(invalid, record); err == nil {
				t.Errorf("invalid observation accepted: %+v", invalid)
			}
		}
	}
}
