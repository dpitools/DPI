package quicengine

import (
	"bytes"
	"fmt"
	"testing"
)

func TestLiveInitialPreservesTokenNumberAndCoalescedPackets(t *testing.T) {
	hello, err := QUICClientHello("live-browser.test")
	if err != nil {
		t.Fatal(err)
	}
	frame, _ := CryptoFrame(0, hello)
	dcid, scid := []byte("liveDCID"), []byte("liveSCID")
	keys, _ := deriveKeys(dcid, false)
	for _, token := range [][]byte{nil, []byte("actual-address-validation-token")} {
		for pnLength := 1; pnLength <= 4; pnLength++ {
			t.Run(fmt.Sprintf("token%d/pn%d", len(token), pnLength), func(t *testing.T) {
				prefix := append([]byte{0xc0 | byte(pnLength-1), 0, 0, 0, 1, byte(len(dcid))}, dcid...)
				prefix = append(append(prefix, byte(len(scid))), scid...)
				prefix = appendVar(prefix, uint64(len(token)))
				prefix = append(prefix, token...)
				tokenEnd := len(prefix)
				payload := append([]byte(nil), frame...)
				payload = append(payload, make([]byte, 1280-len(prefix)-2-pnLength-16-len(payload))...)
				prefix = appendVar(prefix, uint64(len(payload)+pnLength+16))
				pnOffset := len(prefix)
				for i := 0; i < pnLength-1; i++ {
					prefix = append(prefix, 0)
				}
				prefix = append(prefix, 9)
				initial := protectInitialPacket(prefix, pnOffset, 9, payload, keys)
				suffix := append([]byte{0xe0, 0, 0, 0, 1, byte(len(dcid))}, dcid...)
				suffix = append(append(suffix, byte(len(scid))), scid...)
				suffix = appendVar(suffix, 17)
				suffix = append(suffix, make([]byte, 17)...)
				input := append(append([]byte(nil), initial...), suffix...)
				for _, variant := range []int{0, 1, 3, 5, 10} {
					output, err := MutateClientInitial(input, 46, variant)
					if err != nil {
						t.Fatalf("variant %d: %v", variant, err)
					}
					h, err := ParseHeader(output, 0)
					if err != nil || h.TokenLength != uint64(len(token)) || len(output) != len(input) || !bytes.Equal(output[h.Length:], suffix) || !bytes.Equal(output[1:tokenEnd], input[1:tokenEnd]) {
						t.Fatalf("variant %d lost browser datagram fields: %+v %v length %d/%d", variant, h, err, len(output), len(input))
					}
					report := Analyze(output[:h.Length], "strict")
					if !report.Complete || report.Crypto.Hex != hexString(hello) || len(report.Headers) != 1 || report.Headers[0].PacketNumber == nil || *report.Headers[0].PacketNumber != 9 || report.Headers[0].PacketNumberLength != pnLength {
						t.Fatalf("variant %d did not preserve authenticated CRYPTO and packet number: %+v", variant, report)
					}
				}
				if !bytes.Equal(input[:len(initial)], initial) {
					t.Fatal("mutation changed caller input")
				}
			})
		}
	}
}

func TestLiveInitialRejectsInventedBrowserPacketNumbers(t *testing.T) {
	input, err := Case(46, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []int{2, 9} {
		if _, err := MutateClientInitial(input, 46, variant); err == nil {
			t.Fatal("live adapter allocated a packet number outside the browser transport")
		}
	}
}
