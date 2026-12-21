package httpengine

import (
	"bytes"
	"testing"

	"golang.org/x/net/http2/hpack"
)

func TestH2TrailersRequireEndStream(t *testing.T) {
	request, err := Case(27, 0)
	if err != nil {
		t.Fatal(err)
	}
	headerOffset := len(h2Preface) + 9
	request[headerOffset+4] &^= 1 // Keep the request body direction open.
	var block bytes.Buffer
	encoder := hpack.NewEncoder(&block)
	if err = encoder.WriteField(hpack.HeaderField{Name: "x-checksum", Value: "done"}); err != nil {
		t.Fatal(err)
	}
	for _, flags := range []byte{4, 5} {
		input := append([]byte(nil), request...)
		input = append(input, 0, 0, byte(block.Len()), 1, flags, 0, 0, 0, 1)
		input = append(input, block.Bytes()...)
		r := Analyze(input, "strict")
		if flags&1 == 0 && (r.Complete || len(r.Errors) == 0) {
			t.Fatalf("trailers without END_STREAM were accepted: %+v", r)
		}
		if flags&1 != 0 && !r.Complete {
			t.Fatalf("valid terminal trailers rejected: %v", r.Errors)
		}
	}
}

func TestH2RejectsDATAOutsideOpenDirectionalStream(t *testing.T) {
	request, err := Case(27, 0)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte{0, 0, 1, 0, 1, 0, 0, 0, 1, 'x'}
	settingsEnd := len(h2Preface) + 9
	open := append([]byte(nil), request...)
	open[settingsEnd+4] &^= 1 // HEADERS without END_STREAM
	reset := []byte{0, 0, 4, 3, 0, 0, 0, 0, 1, 0, 0, 0, 8}
	for label, input := range map[string][]byte{
		"before-headers":       append(append([]byte(nil), request[:settingsEnd]...), data...),
		"after-end-stream":     append(append([]byte(nil), request...), data...),
		"after-reset":          append(append(append([]byte(nil), open...), reset...), data...),
		"initial-settings-ack": append([]byte(h2Preface), 0, 0, 0, 4, 1, 0, 0, 0, 0),
	} {
		t.Run(label, func(t *testing.T) {
			r := Analyze(input, "strict")
			if r.Complete || len(r.Errors) == 0 {
				t.Fatalf("invalid HTTP/2 stream accepted: %+v", r)
			}
		})
	}
	if r := Analyze(append(open, data...), "strict"); !r.Complete {
		t.Fatalf("valid HEADERS then DATA rejected: %v", r.Errors)
	}
	// END_STREAM may be on HEADERS whose HPACK block finishes in CONTINUATION.
	// The continuation itself must remain valid even though that stream closes.
	continued := append([]byte(nil), request[:settingsEnd]...)
	block := request[settingsEnd+9:]
	continued = append(continued, 0, 0, 1, 1, 1, 0, 0, 0, 1, block[0])
	continued = append(continued, 0, 0, byte(len(block)-1), 9, 4, 0, 0, 0, 1)
	continued = append(continued, block[1:]...)
	if r := Analyze(continued, "strict"); !r.Complete {
		t.Fatalf("END_STREAM interrupted legal CONTINUATION: %v", r.Errors)
	}
}
