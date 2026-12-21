package tcpanalysis

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func TestTCPPCAPRejectsOversizedAndTruncatedRecords(t *testing.T) {
	for name, captured := range map[string]uint32{"truncated": 16, "oversized": 1<<20 + 1} {
		t.Run(name, func(t *testing.T) {
			var input bytes.Buffer
			if err := pcapgo.NewWriter(&input).WriteFileHeader(^uint32(0), layers.LinkTypeEthernet); err != nil {
				t.Fatal(err)
			}
			var record [16]byte
			binary.LittleEndian.PutUint32(record[8:12], captured)
			binary.LittleEndian.PutUint32(record[12:16], captured)
			input.Write(record[:])
			if _, err := AnalyzePCAP(input.Bytes()); err == nil {
				t.Fatal("capture with an incomplete record was accepted")
			}
		})
	}
}
