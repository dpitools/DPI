package server

import (
	"encoding/binary"
	"net"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/google/gopacket/layers"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"medodpi/internal/packet"
)

func TestBrowserRawEvidenceRequiresCompleteTCPHeaders(t *testing.T) {
	frames, err := experiment.Encode([]experiment.Spec{{
		Seq: 10, Ack: 20, Flags: "PA", Window: 1024, TTL: 64, Payload: []byte("decoy client hello"),
		Options: []layers.TCPOption{{OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: make([]byte, 8)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	raw := append([]byte(nil), frames[0].Bytes[14:]...)
	p := packet.Decode(frames[0].Bytes, frames[0].Info, layers.LinkTypeEthernet, 1)
	plan := experiment.RawTCPPlan{
		Client:  net.JoinHostPort(p.Source, strconv.Itoa(int(p.SrcPort))),
		Server:  net.JoinHostPort(p.Destination, strconv.Itoa(int(p.DstPort))),
		Packets: [][]byte{raw},
	}
	for _, tc := range []struct {
		name   string
		offset int
		want   bool
	}{
		{"exact packet", -1, true},
		{"kernel assigned IPv4 ID", 4, true},
		{"changed TCP flags", 20 + 13, false},
		{"changed TCP window", 20 + 14, false},
		{"changed TCP checksum", 20 + 16, false},
		{"changed TCP timestamp", 20 + 22, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := frames[0]
			frame.Bytes = append([]byte(nil), frame.Bytes...)
			if tc.offset >= 0 {
				frame.Bytes[14+tc.offset] ^= 1
			}
			if tc.offset == 4 {
				frame.Bytes[14+10], frame.Bytes[14+11] = 0, 0
				binary.BigEndian.PutUint16(frame.Bytes[14+10:], packet.Sum(frame.Bytes[14:14+20]))
			}
			root := t.TempDir()
			path := filepath.Join(root, "candidate.pcap")
			if err := experiment.WriteCapture(path, []experiment.Fixture{frame}); err != nil {
				t.Fatal(err)
			}
			manager := capture.New(root)
			defer manager.Close()
			if err := manager.Import(path, "candidate.pcap"); err != nil {
				t.Fatal(err)
			}
			b := browserRun{s: &Server{Capture: manager}}
			if got := b.methodRawObserved(plan); got != tc.want {
				t.Fatalf("method packet observed = %t, want %t", got, tc.want)
			}
		})
	}
}
