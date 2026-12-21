package experiment

import (
	"encoding/binary"
	"medodpi/internal/packet"
)

func init() { registerAdvanced(52, method52) }

func manipulateTLSFraming(hello []byte, variant int) []byte {
	hello = append([]byte(nil), hello...)
	record := tlsRecords(hello, 0, false)
	switch variant {
	case 1:
		binary.BigEndian.PutUint16(record[3:], uint16(len(hello)+1))
	case 2:
		record = record[:3]
	case 3:
		return append(record, tlsRecords(hello, 0, false)...)
	case 4:
		hello[3]++
		return tlsRecords(hello, 0, false)
	case 5:
		return tlsRecords(hello[:len(hello)-1], 0, false)
	case 6:
		hello[0] = 255
		return tlsRecords(hello, 0, false)
	case 7:
		return tlsRecords(hello, 7, false)
	case 8:
		if parsed, err := packet.ParseClientHello(hello[4:], 4); err == nil && len(parsed.Extensions) > 0 {
			at := parsed.Extensions[0].Offset - 2
			if at >= 0 && at+2 <= len(hello) {
				hello[at] = 0xff
				hello[at+1] = 0xff
			}
		}
		return tlsRecords(hello, 0, false)
	case 9:
		record[0] = 255
	case 10:
		binary.BigEndian.PutUint16(record[3:], uint16(len(hello)-1))
	}
	return record
}
func method52(c Config) (advancedArtifacts, error) {
	a, hello, err := tlsArtifact(c, 0)
	if err != nil {
		return a, err
	}
	a.Input = manipulateTLSFraming(hello, c.Variant)
	a.Observe = expansionObserve(52, c.Variant)
	return a, nil
}
