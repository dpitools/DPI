package experiment

import (
	"testing"

	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
)

func TestEncodeRejectsOptionsExceedingActualHeaderBounds(t *testing.T) {
	for name, spec := range map[string]Spec{
		"tcp-undeclared-data": {Options: []layers.TCPOption{{OptionType: 30, OptionData: make([]byte, 39)}}},
		"tcp-forged-length":   {Options: []layers.TCPOption{{OptionType: 30, OptionLength: 2, OptionData: make([]byte, 39)}}},
		"ipv4-overflow":       {IPOptions: []layers.IPv4Option{{OptionType: 30, OptionLength: 42, OptionData: make([]byte, 40)}}},
		"ipv4-short-length":   {IPOptions: []layers.IPv4Option{{OptionType: 30, OptionLength: 1}}},
		"ipv4-padded-length":  {IPOptions: make([]layers.IPv4Option, 41)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Encode([]Spec{spec}); err == nil {
				t.Fatal("out-of-bounds packet header was encoded")
			}
		})
	}
}

func TestEncodeBadChecksumChangesOnlyChecksumBytes(t *testing.T) {
	for name, spec := range map[string]Spec{
		"ipv4":         {TTL: 64, Flags: "PA", Seq: 1001, Ack: 5001},
		"ipv4-options": {TTL: 64, Flags: "PA", Seq: 1001, Ack: 5001, IPOptions: []layers.IPv4Option{{OptionType: 1}, {OptionType: 1}, {OptionType: 1}, {OptionType: 1}}},
		"ipv6":         {IPv6: true, TTL: 64, Flags: "PA", Seq: 1001, Ack: 5001},
	} {
		t.Run(name, func(t *testing.T) {
			valid, err := Encode([]Spec{spec})
			if err != nil {
				t.Fatal(err)
			}
			spec.BadChecksum = true
			invalid, err := Encode([]Spec{spec})
			if err != nil {
				t.Fatal(err)
			}
			p := packet.Decode(valid[0].Bytes, valid[0].Info, layers.LinkTypeEthernet, 1)
			q := packet.Decode(invalid[0].Bytes, invalid[0].Info, layers.LinkTypeEthernet, 1)
			if p.Checksum != "valid" || q.Checksum != "invalid or TX offload artifact" {
				t.Fatalf("checksum injection did not target TCP: valid=%s invalid=%s", p.Checksum, q.Checksum)
			}
			checksumAt := 14 + p.IPHeaderLength + 16
			for i := range valid[0].Bytes {
				if i != checksumAt && valid[0].Bytes[i] != invalid[0].Bytes[i] {
					t.Fatalf("TCP checksum injection changed unrelated byte %d", i)
				}
			}
		})
	}
}
