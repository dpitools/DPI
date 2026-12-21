package experiment

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"testing"

	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func TestImportedExperimentPCAPRejectsOversizedAndTruncatedRecords(t *testing.T) {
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
			c := defaults(Config{Method: 48, InputBase64: base64.StdEncoding.EncodeToString(input.Bytes())})
			if _, err := makeAdvancedArtifacts(c); err == nil {
				t.Fatal("imported capture with an incomplete record was accepted")
			}
		})
	}
}
