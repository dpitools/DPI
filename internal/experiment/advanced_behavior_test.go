package experiment

import (
	"context"
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/dnsengine"
	"medodpi/internal/protocol/httpengine"
	"medodpi/internal/protocol/quicengine"
	"medodpi/internal/protocol/tcpanalysis"
	"testing"
)

func TestMethods24Through41IndividualProtocolBehavior(t *testing.T) {
	for id := 24; id <= 41; id++ {
		t.Run(fmt.Sprintf("method%02d", id), func(t *testing.T) {
			c := defaults(Config{Method: id, Trials: 1})
			a, err := makeAdvancedArtifacts(c)
			if err != nil {
				t.Fatal(err)
			}
			baseline, err := AnalyzeProtocol(context.Background(), a.Protocol, a.Baseline, nil, c.Transport)
			if err != nil || len(baseline.Results) == 0 || !baseline.Results[0].Complete {
				t.Fatalf("baseline: %+v %v", baseline, err)
			}
			r, err := AnalyzeProtocol(context.Background(), a.Protocol, a.Input, nil, c.Transport)
			if err != nil || len(r.Results) == 0 || a.Observe == nil || a.Observe(r) == nil {
				t.Fatalf("method interpretation missing: %v", err)
			}
			first := r.Results[0]
			check := func(ok bool, detail string) {
				t.Helper()
				if !ok {
					t.Fatal(detail)
				}
			}
			switch id {
			case 24:
				check(len(first.Errors) > 0 && len(r.Differences) > 0, "CL/TE framing ambiguity lost")
			case 25, 26:
				messages := first.Fields["Messages"].([]httpengine.Message)
				check(len(messages) == 1 && messages[0].URIHost != messages[0].HeaderHost, "authority disagreement lost")
				if id == 26 {
					check(messages[0].Version == "HTTP/1.0", "downgrade missing")
				}
			case 27:
				frames := first.Fields["Frames"].([]httpengine.H2Frame)
				check(len(frames) == 2 && frames[0].Type == "SETTINGS" && frames[1].StreamID == 1 && frames[1].Type == "HEADERS", "h2c frame state lost")
			case 28:
				check(len(first.Errors) > 0 && len(r.Differences) > 0, "line-ending differential lost")
			case 29:
				messages := first.Fields["Messages"].([]dnsengine.Message)
				check(len(first.Errors) > 0 && messages[0].MaxPointerDepth > 32, "deep-pointer limit hidden")
			case 30:
				messages := first.Fields["Messages"].([]dnsengine.Message)
				check(len(first.Errors) > 0 && messages[0].Header.Answers == 2, "count mismatch hidden")
			case 31, 32, 33, 34:
				v := first.Fields["Analysis"].(quicengine.Result)
				check(v.Authenticated, "Initial authentication failed")
				switch id {
				case 31:
					check(v.Frames[0].Name == "ACK" && v.Frames[1].Name == "CRYPTO", "ACK prefix missing")
				case 32:
					check(len(v.Crypto.Missing) > 0 && !v.Complete, "high-offset gap hidden")
				case 33:
					check(len(v.Handshakes) == 2, "multiple ClientHellos merged")
				case 34:
					check(v.Handshakes[0].SNI[0].Unicode == "bücher.example", "IDNA interpretation missing")
				}
			case 35, 36:
				v := first.Fields["Analysis"].(tcpanalysis.Report)
				if id == 35 {
					check(len(v.Responses) == 1 && v.Responses[0].Classification == "CONSISTENT_WITH_OBSERVED_RECEIVE_SEQUENCE", "response consistency wrong")
				} else {
					check(len(v.SYNSequences) >= 3 && v.SYNSequences[0] != v.SYNSequences[1] && v.SYNSequences[0] == v.SYNSequences[2], "triple SYN sequence missing")
				}
			case 37, 38, 39, 40:
				v := packet.AnalyzeTLS(a.Input, 0)
				check(v.Complete && len(v.Handshakes) == 1, "ClientHello reconstruction failed")
				switch id {
				case 37:
					check(len(a.CandidateFrames) > 10, "TCP header fragmentation missing")
				case 38:
					check(len(v.Records) > 1 && v.Records[0].Version != v.Records[1].Version, "mixed versions missing")
				case 39:
					check(len(v.Handshakes[0].RecordIndices) > 1 && v.Handshakes[0].ClientHello.SNI == "example.test", "SNI fragmentation lost")
				case 40:
					check(v.Handshakes[0].ClientHello.PaddingLength == 4096, "size inflation padding missing")
				}
			case 41:
				check(len(r.Differences) > 0 && first.Fields["FinalProtocol"] == "HTTP" && r.Results[1].Fields["FinalProtocol"] == "SSH", "staged recognition transition lost")
			}
			bad, err := AnalyzeProtocol(context.Background(), a.Protocol, []byte{0xff}, nil, c.Transport)
			if err == nil && id != 41 {
				check(!bad.Results[0].Complete, "malformed input accepted as complete")
			}
			c.ParserProfiles = []string{"nonexistent"}
			if _, err := Validate(c); err == nil {
				t.Fatal("invalid method parser configuration accepted")
			}
		})
	}
}

func TestAllDeclaredAdvancedVariantsGenerateBoundedAnalyzableArtifacts(t *testing.T) {
	for _, method := range Methods() {
		if method.ID < 24 || method.ID == 42 {
			continue
		}
		for variant := range method.Variants {
			c := defaults(Config{Method: method.ID, Variant: variant, Trials: 1})
			if _, err := Validate(c); err != nil {
				t.Fatalf("method %d variant %d validation: %v", method.ID, variant, err)
			}
			a, err := makeAdvancedArtifacts(c)
			if err != nil {
				t.Fatalf("method %d variant %d setup: %v", method.ID, variant, err)
			}
			if _, err := AnalyzeProtocol(context.Background(), a.Protocol, a.Input, nil, c.Transport); err != nil {
				t.Fatalf("method %d variant %d analysis: %v", method.ID, variant, err)
			}
		}
	}
}
