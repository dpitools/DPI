package quicengine

import "testing"

func TestFrameOffsetAndLengthCannotExceedQUICStreamLimit(t *testing.T) {
	const maximum = uint64(1<<62 - 1)
	for _, kind := range []byte{6, 0x0e} {
		for _, offset := range []uint64{maximum - 1, maximum} {
			frame := []byte{kind}
			if kind != 6 {
				frame = appendVar(frame, 0) // STREAM ID.
			}
			frame = appendVar(frame, offset)
			frame = appendVar(frame, 1)
			frame = append(frame, 'x')
			_, err := ParseFrames(frame)
			if offset == maximum && err == nil {
				t.Fatalf("frame type %d accepted a final offset beyond 62 bits", kind)
			}
			if offset < maximum && err != nil {
				t.Fatalf("valid final stream offset rejected: %v", err)
			}
		}
	}
	if _, err := CryptoFrame(maximum, []byte{'x'}); err == nil {
		t.Fatal("CRYPTO builder accepted a final offset beyond 62 bits")
	}
	if _, err := CryptoFrame(maximum, nil); err != nil {
		t.Fatalf("empty CRYPTO frame at maximum offset rejected: %v", err)
	}
}

func TestQUICFrameSemanticBounds(t *testing.T) {
	for _, kind := range []byte{0x12, 0x13, 0x16, 0x17} {
		for _, count := range []uint64{1 << 60, 1<<60 + 1} {
			_, err := ParseFrames(appendVar([]byte{kind}, count))
			if count > 1<<60 && err == nil {
				t.Fatalf("frame type %d accepted an unencodable stream count", kind)
			}
			if count == 1<<60 && err != nil {
				t.Fatalf("maximum legal stream count rejected: %v", err)
			}
		}
	}
	if _, err := ParseFrames([]byte{7, 0}); err == nil {
		t.Fatal("empty NEW_TOKEN accepted")
	}
	if _, err := ParseFrames([]byte{7, 1, 'x'}); err != nil {
		t.Fatalf("nonempty NEW_TOKEN rejected: %v", err)
	}
}
