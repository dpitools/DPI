package capture_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"medodpi/internal/capture"
	"os"
	"path/filepath"
	"testing"
)

func ngBlock(kind uint32, body []byte) []byte {
	size := 12 + (len(body)+3)&^3
	out := make([]byte, size)
	binary.LittleEndian.PutUint32(out, kind)
	binary.LittleEndian.PutUint32(out[4:], uint32(size))
	copy(out[8:], body)
	binary.LittleEndian.PutUint32(out[size-4:], uint32(size))
	return out
}

func ngOption(code uint16, value []byte) []byte {
	out := make([]byte, 4+(len(value)+3)&^3)
	binary.LittleEndian.PutUint16(out, code)
	binary.LittleEndian.PutUint16(out[2:], uint16(len(value)))
	copy(out[4:], value)
	return out
}

func ngWithInterfaceOptions(options []byte) []byte {
	section := simplePacketSection(binary.LittleEndian, 65535, 0, 0)[:28]
	iface := make([]byte, 8)
	binary.LittleEndian.PutUint16(iface, 1)
	binary.LittleEndian.PutUint32(iface[4:], 65535)
	return append(section, ngBlock(1, append(iface, options...))...)
}

func TestMalformedPCAPNGOptionsReturnErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"short timestamp offset", ngWithInterfaceOptions(ngOption(14, []byte{1}))},
		{"empty timestamp resolution", ngWithInterfaceOptions(ngOption(9, nil))},
		{"binary timestamp overflow", ngWithInterfaceOptions(ngOption(9, []byte{0xc0}))},
		{"decimal timestamp overflow", ngWithInterfaceOptions(ngOption(9, []byte{64}))},
		{"empty capture filter", ngWithInterfaceOptions(ngOption(11, nil))},
		{"option extends beyond block", ngWithInterfaceOptions([]byte{2, 0, 255, 255})},
		{"short statistics counter", append(ngWithInterfaceOptions(nil), ngBlock(5, append(make([]byte, 12), ngOption(4, []byte{1})...))...)},
		{"packet body missing after header", append(ngWithInterfaceOptions(nil), ngBlock(6, make([]byte, 20))[:8]...)},
		{"section magic missing after header", append(ngWithInterfaceOptions(nil), ngWithInterfaceOptions(nil)[:8]...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "malformed.pcapng")
			if err := os.WriteFile(path, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := capture.ValidateFile(path); err == nil {
				t.Error("malformed metadata passed preflight")
			}
			// Also check direct streaming callers, which do not run file preflight.
			r, err := capture.NewReader(bytes.NewReader(tc.data))
			if err == nil {
				_, _, _, err = r.Read()
			}
			if err == nil || err == io.EOF {
				t.Errorf("malformed streaming metadata was accepted: %v", err)
			}
		})
	}
}

func TestStreamingPCAPNGBoundsPacketLengthBeforeAllocation(t *testing.T) {
	body := make([]byte, 20)
	binary.LittleEndian.PutUint32(body[12:], 1<<30)
	binary.LittleEndian.PutUint32(body[16:], 1<<30)
	r, err := capture.NewReader(bytes.NewReader(append(ngWithInterfaceOptions(nil), ngBlock(6, body)...)))
	if err == nil {
		_, _, _, err = r.Read()
	}
	if err == nil || err == io.EOF {
		t.Fatalf("impossible packet length did not fail: %v", err)
	}
}

func FuzzCaptureReader(f *testing.F) {
	f.Add(simplePacketSection(binary.LittleEndian, 65535, 4, 4))
	f.Add(simplePacketSection(binary.BigEndian, 61, 1514, 61))
	f.Add(ngWithInterfaceOptions(ngOption(9, []byte{0xc0})))
	f.Add(ngWithInterfaceOptions(ngOption(14, []byte{1})))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		reader, err := capture.NewReader(bytes.NewReader(data))
		if err != nil {
			return
		}
		// Each record needs a header, so this also catches decoder loops that
		// accidentally return packets without consuming the input.
		for i := 0; i <= len(data); i++ {
			if _, _, _, err := reader.Read(); err != nil {
				return
			}
		}
		t.Fatal("capture reader made no forward progress")
	})
}
