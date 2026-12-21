package dnsengine

import "encoding/binary"

func question(name []byte, typ, class uint16) []byte {
	b := append([]byte(nil), name...)
	return append(b, byte(typ>>8), byte(typ), byte(class>>8), byte(class))
}

func extendedCase(id, variant int) []byte {
	name := []byte{8, 'e', 'n', 'd', 'p', 'o', 'i', 'n', 't', 4, 't', 'e', 's', 't', 0}
	other := []byte{7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 4, 't', 'e', 's', 't', 0}
	b := []byte{0x4d, 0x44, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	if id == 44 {
		b = append(b, question(name, 1, 1)...)
		if variant == 1 {
			return b
		}
		binary.BigEndian.PutUint16(b[4:6], 2)
		q := question(other, 1, 1)
		switch variant {
		case 2:
			binary.BigEndian.PutUint16(b[4:6], 3)
			q = append(q, question([]byte{0xc0, 12}, 1, 1)...)
		case 3:
			return b // Declared second question absent.
		case 4:
			q = question(other, 28, 1)
		case 5:
			q = question(other, 1, 3)
		case 6:
			q = question([]byte{0xc0, 12}, 1, 1)
		case 7:
			q = q[:len(q)-2]
		case 8:
			binary.BigEndian.PutUint16(b[4:6], 1)
		case 9:
			q = question([]byte{5, 'd', 'e', 'c', 'o', 'y', 4, 't', 'e', 's', 't', 0}, 1, 1)
		}
		return append(b, q...)
	}
	if variant == 1 {
		return append(b, question(name, 1, 1)...)
	}
	if variant == 6 || variant == 7 {
		target := []byte{0xff, 0xff}
		if variant == 7 {
			target = []byte{0xc0, 12}
		}
		return append(b, question(target, 1, 1)...)
	}
	if variant == 3 || variant == 5 {
		b = append(b, question(name, 1, 1)...)
		if variant == 5 {
			binary.BigEndian.PutUint16(b[4:6], 2)
			// endpoint + pointer to the earlier test suffix.
			b = append(b, question(append(append([]byte(nil), name[:9]...), 0xc0, 21), 1, 1)...)
			return b
		}
		binary.BigEndian.PutUint16(b[10:12], 1)
		// Additional A owner references the question's name.
		return append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 127, 0, 0, 1)
	}
	if variant == 4 {
		b = append(b, question(name, 1, 1)...)
		binary.BigEndian.PutUint16(b[10:12], 1)
		// OPT owner=root, UDP size=1232, padding option (code 12).
		return append(b, 0, 0, 41, 4, 208, 0, 0, 0, 0, 0, 8, 0, 12, 0, 4, 0, 0, 0, 0)
	}
	// A forward question reference into a later additional record or EDNS option.
	b = append(b, question([]byte{0xc0, 18}, 1, 1)...)
	binary.BigEndian.PutUint16(b[10:12], 1)
	if variant == 2 {
		// An opaque EDNS padding option contains name-shaped bytes. The
		// permissive model follows them; strict DNS rejects the forward pointer.
		b[13] = 33
		b = append(b, 0, 0, 41, 4, 208, 0, 0, 0, 0, 0, byte(4+len(name)), 0, 12, 0, byte(len(name)))
		return append(b, name...)
	}
	b = append(b, name...)
	return append(b, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 127, 0, 0, 1)
}
