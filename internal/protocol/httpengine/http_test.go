package httpengine

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"medodpi/internal/protocol/differential"
)

func messages(r Report) []Message { v, _ := r.Fields["Messages"].([]Message); return v }
func TestValidHTTPAndIndependentReferenceAgree(t *testing.T) {
	for _, input := range []string{
		"GET / HTTP/1.1\r\nHost: endpoint.test\r\nX-Test: first\r\nX-Test: second\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: endpoint.test\r\nContent-Length: 4\r\n\r\nTESTGET /next HTTP/1.1\r\nHost: endpoint.test\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: endpoint.test\r\nTransfer-Encoding: chunked\r\n\r\n4\r\nTEST\r\n0\r\n\r\n",
		"GET / HTTP/1.0\r\n\r\n",
		"CONNECT endpoint.test:443 HTTP/1.1\r\nHost: endpoint.test:443\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\nTEST",
		"HTTP/1.1 204 No Content\r\n\r\n",
	} {
		t.Run(strings.Split(input, "\r\n")[0], func(t *testing.T) {
			a, b := Analyze([]byte(input), "strict"), Analyze([]byte(input), "reference")
			if !a.Complete || !b.Complete {
				t.Fatalf("valid message rejected: strict=%+v reference=%+v", a.Errors, b.Errors)
			}
			report := differential.Compare([]byte(input), a, b)
			if len(report.Differences) != 0 {
				t.Fatalf("semantic reference mismatch: %+v", report.Differences)
			}
		})
	}
}
func TestEachHTTPResearchEntryHasIndependentControls(t *testing.T) {
	for id := 24; id <= 28; id++ {
		t.Run(string(rune('A'+id-24)), func(t *testing.T) {
			input, e := Case(id, 0)
			if e != nil {
				t.Fatal(e)
			}
			control, e := Case(id, 1)
			if e != nil {
				t.Fatal(e)
			}
			if bytes.Equal(input, control) {
				t.Fatalf("method %d has identical control", id)
			}
			strict, experimental := Analyze(input, "strict"), Analyze(input, "experimental-cl")
			if id != 27 && len(differential.Compare(input, strict, experimental).Differences) == 0 {
				t.Fatalf("method %d comparison did not identify expected policy difference", id)
			}
			if !Analyze(control, "strict").Complete {
				t.Fatalf("method %d baseline invalid", id)
			}
			if id == 27 && (!strict.Complete || strict.Protocol != "HTTP/2") {
				t.Fatal("h2c framing did not decode")
			}
		})
	}
}
func TestHTTPFramingRejectionsAndBounds(t *testing.T) {
	cases := []string{
		"GET / HTTP/1.1\r\nHost: a.test\r\nHost: b.test\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: a.test\r\nContent-Length: 4\r\nContent-Length: 5\r\n\r\n12345",
		"POST / HTTP/1.1\r\nHost: a.test\r\nContent-Length: -1\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: a.test\r\nTransfer-Encoding: chunked\r\n\r\nffffffffffffffff\r\nx",
		"POST / HTTP/1.1\r\nHost: a.test\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nx\r\n0\r\nContent-Length: 0\r\n\r\n",
		"GET / HTTP/1.1\r\nHost : a.test\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: a.test\r\nInjected: a\x00b\r\n\r\n",
		strings.Repeat("x", differential.MaxInput+1),
	}
	for _, input := range cases {
		r := Analyze([]byte(input), "strict")
		if r.Complete || len(r.Errors) == 0 {
			t.Fatalf("invalid input accepted: %.90q", input)
		}
	}
	if r := Analyze([]byte("GET / HTTP/1.1\r\nHost: a.test\r\n\r\n"), "does-not-exist"); len(r.Errors) == 0 {
		t.Fatal("unknown profile accepted")
	}
}
func TestH2FrameAndHPACKValidation(t *testing.T) {
	input, _ := Case(27, 0)
	good := Analyze(input, "strict")
	if !good.Complete {
		t.Fatalf("valid h2: %+v", good.Errors)
	}
	frames := good.Fields["Frames"].([]H2Frame)
	if len(frames) != 2 || frames[1].Type != "HEADERS" {
		t.Fatal("HTTP/2 frames missing")
	}
	for _, bad := range [][]byte{input[:len(input)-1], append([]byte(h2Preface), 0, 0, 1, 6, 0, 0, 0, 0, 0, 0), append([]byte(h2Preface), 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 9, 4, 0, 0, 0, 1)} {
		if r := Analyze(bad, "strict"); r.Complete || len(r.Errors) == 0 {
			t.Fatal("malformed HTTP/2 accepted")
		}
	}
}
func TestParserAdapterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := (Adapter{Profile: "strict"}).Parse(ctx, []byte("x")); e == nil {
		t.Fatal("cancelled parser executed")
	}
}
func FuzzHTTPParsers(f *testing.F) {
	for id := 24; id <= 28; id++ {
		b, _ := Case(id, 0)
		f.Add(b)
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			t.Skip()
		}
		for _, p := range []string{"strict", "reference", "experimental-cl", "experimental-te"} {
			r := Analyze(b, p)
			if r.Unconsumed < 0 || r.Unconsumed > len(b) {
				t.Fatal("invalid unconsumed extent")
			}
			for _, bound := range r.Boundaries {
				if bound.Start < 0 || bound.End < bound.Start || bound.End > len(b) {
					t.Fatal("invalid boundary")
				}
			}
		}
	})
}

func TestChunkExtensionsAndMissingH2PseudoHeaders(t *testing.T) {
	prefix := "POST / HTTP/1.1\r\nHost: endpoint.test\r\nTransfer-Encoding: chunked\r\n\r\n"
	valid := prefix + "1;flag;value=\"a;b\"\r\nx\r\n0\r\n\r\n"
	if r := Analyze([]byte(valid), "strict"); !r.Complete {
		t.Fatalf("valid chunk extensions: %v", r.Errors)
	}
	for _, suffix := range []string{"1;\r\nx\r\n0\r\n\r\n", "1;bad=\"unterminated\r\nx\r\n0\r\n\r\n"} {
		if Analyze([]byte(prefix+suffix), "strict").Complete {
			t.Fatal("malformed chunk extension accepted")
		}
	}
	if e := validateH2Headers([]Header{{Name: ":method", Value: "GET"}}, false); e == nil {
		t.Fatal("missing request pseudo-headers accepted")
	}
	if e := validateH2Headers([]Header{{Name: ":status", Value: "abc"}}, false); e == nil {
		t.Fatal("invalid status accepted")
	}
	if e := validateH2Headers([]Header{{Name: ":method", Value: "GET"}}, true); e == nil {
		t.Fatal("pseudo-header in trailers accepted")
	}
}
func BenchmarkHTTPAnalyze(b *testing.B) {
	input, _ := Case(24, 1)
	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	for i := 0; i < b.N; i++ {
		Analyze(input, "strict")
	}
}
