package dnsengine

import (
	"encoding/binary"
	"fmt"
)

// Case produces bounded local/offline DNS artifacts for entries 29 and 30.
func Case(id, variant int) ([]byte, error) {
	if variant < 0 || variant > 10 {
		return nil, fmt.Errorf("DNS case variant must be 0 through 10")
	}
	b := []byte{0x4d, 0x44, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 8, 'e', 'n', 'd', 'p', 'o', 'i', 'n', 't', 4, 't', 'e', 's', 't', 0, 0, 1, 0, 1}
	switch id {
	case 43, 44:
		limit := 7
		if id == 44 {
			limit = 9
		}
		if variant > limit {
			return nil, fmt.Errorf("DNS method %d variant must be 0 through %d", id, limit)
		}
		return extendedCase(id, variant), nil
	case 29:
		if variant == 1 {
			return b, nil
		} // Uncompressed baseline.
		if variant == 2 {
			b[12] = 0xc0
			b[13] = 12
			return b[:18], nil
		}
		if variant == 3 {
			b[12] = 0xff
			b[13] = 0xff
			return b[:18], nil
		}
		count := 40
		if variant > 3 {
			count = variant * 10
		}
		binary.BigEndian.PutUint16(b[10:12], uint16(count))
		// This remains a query. Additional TXT owner names chain backward to the
		// first question, allowing a resolver to exercise real query compatibility.
		b[2] = 1
		b[3] = 0
		previous := 12
		for i := 0; i < count; i++ {
			here := len(b)
			b = append(b, 0xc0|byte(previous>>8), byte(previous), 0, 16, 0, 1, 0, 0, 0, 30, 0, 1, 0)
			previous = here
		}
		return b, nil
	case 30:
		if variant == 1 {
			return b, nil
		}
		if variant == 2 {
			b[2] |= 2
			return b, nil
		} // TC is legal and distinct from malformed wire data.
		if variant == 3 {
			b[3] |= 0x40
			return b, nil
		} // Reserved Z bit; AD/CD are not mislabeled reserved.
		switch variant {
		case 4:
			binary.BigEndian.PutUint16(b[8:10], 1)
			return b, nil
		case 5:
			binary.BigEndian.PutUint16(b[10:12], 1)
			return b, nil
		case 6:
			b[2] |= 0x78
			return b, nil
		case 7:
			b[2] |= 0x80
			return b, nil
		case 8:
			b[3] |= 0x20
			return b, nil
		case 9:
			b[3] |= 0x10
			return b, nil
		case 10:
			binary.BigEndian.PutUint16(b[10:12], 1)
			return append(b, 0, 0, 41, 4, 208, 0, 0, 0, 0, 0, 0), nil
		}
		binary.BigEndian.PutUint16(b[6:8], 2)
		return b, nil
	}
	return nil, fmt.Errorf("DNS engine has no research case %d", id)
}
