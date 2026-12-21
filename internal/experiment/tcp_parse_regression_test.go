package experiment

import (
	"context"
	"testing"
)

func TestTCPParsersRejectEmptyAndMalformedCaptureEvidence(t *testing.T) {
	empty, err := fixturesPCAP(nil)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := tcpFrames(defaults(Config{}), []byte("COMPLETE_OBSERVED_PREFIX"), 1460)
	if err != nil {
		t.Fatal(err)
	}
	bad := frames[3]
	bad.Bytes = append([]byte(nil), bad.Bytes[:44]...)
	bad.Info.CaptureLength = len(bad.Bytes)
	malformed, err := fixturesPCAP(append(frames, bad))
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"shared-observer", "first-arrival", "last-arrival"} {
		for label, input := range map[string][]byte{"empty": empty, "malformed-after-valid-prefix": malformed} {
			t.Run(profile+"/"+label, func(t *testing.T) {
				r, err := AnalyzeProtocol(context.Background(), "TCP", input, []string{profile}, "tcp")
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Results) != 1 || r.Results[0].Complete {
					t.Fatalf("missing/malformed TCP evidence reported complete: %+v", r.Results)
				}
			})
		}
	}
}
