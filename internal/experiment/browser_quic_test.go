package experiment

import (
	"bytes"
	"fmt"
	"testing"

	"medodpi/internal/protocol/quicengine"
)

func TestBrowserQUICPlansUseActualInitial(t *testing.T) {
	hello, err := quicengine.QUICClientHello("actual-browser.test")
	if err != nil {
		t.Fatal(err)
	}
	frame, _ := quicengine.CryptoFrame(0, hello)
	original, err := quicengine.BuildInitial([]byte("REALCID1"), []byte("REALCID2"), 9, frame)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Config{{Method: 31, Variant: 0}, {Method: 32, Variant: 0}, {Method: 33, Variant: 2}, {Method: 34, Variant: 0}, {Method: 45, Variant: 0}, {Method: 45, Variant: 1}, {Method: 46, Variant: 0}, {Method: 46, Variant: 1}, {Method: 46, Variant: 3}, {Method: 46, Variant: 5}, {Method: 46, Variant: 10}, {Method: 50, Variant: 0}} {
		p, err := CalculateBrowserQUIC(c, original)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if err = ValidateBrowserQUIC(c, p); err != nil {
			t.Fatal(err)
		}
		if c.Method == 50 || c.Method == 45 && c.Variant == 1 || c.Method == 46 && c.Variant == 1 {
			if !bytes.Equal(p.Candidate, original) {
				t.Fatal("control changed actual datagram")
			}
		} else {
			hdr, err := quicengine.ParseHeader(p.Candidate, 0)
			if err != nil || hdr.DestinationCID != "5245414c43494431" || hdr.SourceCID != "5245414c43494432" {
				t.Fatalf("real IDs lost: %+v, %v", hdr, err)
			}
		}
		p.Candidate[0] ^= 1
		if ValidateBrowserQUIC(c, p) == nil {
			t.Fatal("tampered candidate accepted")
		}
	}
	corrupted := append([]byte(nil), original...)
	corrupted[len(corrupted)-1] ^= 1
	if _, err = CalculateBrowserQUIC(Config{Method: 50, Variant: 0}, corrupted); err == nil {
		t.Fatal("unauthenticated control accepted")
	}
}

func TestBrowserQUICAllAdvertisedVariantsProduceValidatedPlans(t *testing.T) {
	hello, err := quicengine.QUICClientHello("actual-browser.test")
	if err != nil {
		t.Fatal(err)
	}
	frame, _ := quicengine.CryptoFrame(0, hello)
	original, err := quicengine.BuildInitial([]byte("REALCID1"), []byte("REALCID2"), 9, frame)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range Methods() {
		if !BrowserQUICMethod(method.ID) {
			continue
		}
		for variant := range method.Variants {
			c := Config{Method: method.ID, Variant: variant}
			if len(BrowserQUICMethodRequirements(c)) > 0 {
				continue
			}
			t.Run(fmt.Sprintf("method%d/variant%d", c.Method, c.Variant), func(t *testing.T) {
				p, err := CalculateBrowserQUIC(c, original)
				if err != nil {
					t.Fatal(err)
				}
				if err = ValidateBrowserQUIC(c, p); err != nil {
					t.Fatal(err)
				}
				diagnostic, preserved := BrowserQUICOperation(c)
				if p.Diagnostic != diagnostic || p.HandshakeTranscriptPreserved != preserved {
					t.Fatal("reported operation differs from selected variant")
				}
				if !diagnostic && preserved {
					report := quicengine.Analyze(p.Candidate, "strict")
					if !report.Complete || report.Crypto.Hex != fmt.Sprintf("%x", hello) {
						t.Fatalf("browsing-compatible variant changed its CRYPTO stream: %+v", report)
					}
				}
			})
		}
	}
}

func TestBrowserQUICRejectsUnavailableTransportVariants(t *testing.T) {
	for _, c := range []Config{{Method: 42, Variant: 0}, {Method: 46, Variant: 2}, {Method: 46, Variant: 9}, {Method: 50, Variant: 7}, {Method: 31, Variant: 0, Browser: &BrowserConfig{Browser: "manual", Mode: "DIRECT"}}, {Method: 31, Variant: 0, Browser: &BrowserConfig{Browser: "chromium", Mode: "VPN_PROXY"}}} {
		if len(BrowserQUICMethodRequirements(c)) == 0 {
			t.Fatalf("unsupported adapter exposed: %+v", c)
		}
	}
}
