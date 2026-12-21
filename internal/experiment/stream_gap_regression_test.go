package experiment

import (
	"context"
	"testing"
)

func TestProtocolConsumersRejectMissingStreamTailBeforeFIN(t *testing.T) {
	c := defaults(Config{Method: 47})
	for _, payload := range []string{"", "GET / HTTP/1.1\r\nHost: example.test\r\n\r\n"} {
		frames, err := tcpFrames(c, []byte(payload), 1460)
		if err != nil {
			t.Fatal(err)
		}
		fin := common(c)
		fin.Flags, fin.Seq, fin.Payload = "FA", c.Seq+uint32(len(payload))+4, nil
		ending, err := Encode([]Spec{fin})
		if err != nil {
			t.Fatal(err)
		}
		input, err := fixturesPCAP(append(frames, ending...))
		if err != nil {
			t.Fatal(err)
		}
		for _, protocol := range []string{"TCP", "HTTP-STREAM", "TCP-URG", "TCP-SYN-DATA", "TCP-MSS"} {
			profiles := []string{"first-arrival", "last-arrival"}
			if protocol == "TCP" {
				profiles = append(profiles, "shared-observer")
			}
			if protocol != "TCP" && protocol != "HTTP-STREAM" {
				profiles = []string{"rfc9293"}
			}
			r, err := AnalyzeProtocol(context.Background(), protocol, input, profiles, "tcp")
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range r.Results {
				if p.Complete {
					t.Fatalf("%s/%s accepted missing tail with %d observed payload bytes", protocol, p.Profile, len(payload))
				}
			}
		}
	}
}
