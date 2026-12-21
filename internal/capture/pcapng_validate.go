package capture

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Validate each bounded block before pcapgo sees it. Its decoder trusts option
// lengths and timestamp divisors, including on streaming paths without preflight.
type validatedNGReader struct {
	in       io.Reader
	order    binary.ByteOrder
	snaplens []uint32
	pending  []byte
}

func (r *validatedNGReader) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	if len(r.pending) == 0 {
		block, err := r.readBlock()
		if err != nil {
			return 0, err
		}
		r.pending = block
	}
	n := copy(out, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *validatedNGReader) readBlock() ([]byte, error) {
	var header [12]byte
	if _, err := io.ReadFull(r.in, header[:8]); err != nil {
		return nil, err
	}
	section := binary.LittleEndian.Uint32(header[:4]) == 0x0a0d0d0a
	used := 8
	if section {
		if _, err := io.ReadFull(r.in, header[8:]); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		used = 12
		switch binary.LittleEndian.Uint32(header[8:]) {
		case 0x1a2b3c4d:
			r.order = binary.LittleEndian
		case 0x4d3c2b1a:
			r.order = binary.BigEndian
		default:
			return nil, fmt.Errorf("invalid PCAPNG byte-order magic")
		}
	} else if r.order == nil {
		return nil, fmt.Errorf("PCAPNG must begin with a section header")
	}
	size := r.order.Uint32(header[4:8])
	if size < 12 || size%4 != 0 || size > 16*1024*1024 {
		return nil, fmt.Errorf("invalid or excessive PCAPNG block length")
	}
	block := make([]byte, int(size))
	copy(block, header[:used])
	if _, err := io.ReadFull(r.in, block[used:]); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	if r.order.Uint32(block[len(block)-4:]) != size {
		return nil, fmt.Errorf("mismatched PCAPNG block trailer")
	}
	if err := r.validateBlock(block); err != nil {
		return nil, err
	}
	return block, nil
}

func (r *validatedNGReader) validateBlock(block []byte) error {
	kind := r.order.Uint32(block[:4])
	options := -1
	switch kind {
	case 0x0a0d0d0a:
		if len(block) < 28 {
			return fmt.Errorf("truncated PCAPNG section header")
		}
		r.snaplens = nil
		options = 24
	case 1:
		if len(block) < 20 {
			return fmt.Errorf("truncated PCAPNG interface block")
		}
		snaplen := r.order.Uint32(block[12:16])
		if snaplen > 1024*1024 {
			return fmt.Errorf("interface snapshot length exceeds 1 MiB")
		}
		r.snaplens = append(r.snaplens, snaplen)
		options = 16
	case 2, 6:
		if len(block) < 32 {
			return fmt.Errorf("truncated PCAPNG packet block")
		}
		iface := r.order.Uint32(block[8:12])
		if kind == 2 {
			iface = uint32(r.order.Uint16(block[8:10]))
		}
		captured, original := r.order.Uint32(block[20:24]), r.order.Uint32(block[24:28])
		if uint64(iface) >= uint64(len(r.snaplens)) || captured > 1024*1024 || captured > original || uint64((captured+3)&^3) > uint64(len(block)-32) {
			return fmt.Errorf("invalid PCAPNG packet length or interface")
		}
		options = 28 + int((captured+3)&^3)
	case 3:
		if len(block) < 16 || len(r.snaplens) == 0 {
			return fmt.Errorf("invalid PCAPNG simple packet block")
		}
		captured := r.order.Uint32(block[8:12])
		if r.snaplens[0] != 0 {
			captured = min(captured, r.snaplens[0])
		}
		if captured > 1024*1024 || uint64((captured+3)&^3) != uint64(len(block)-16) {
			return fmt.Errorf("invalid simple packet block length")
		}
	case 5:
		if len(block) < 24 || uint64(r.order.Uint32(block[8:12])) >= uint64(len(r.snaplens)) {
			return fmt.Errorf("invalid PCAPNG interface statistics block")
		}
		options = 20
	}
	if options >= 0 {
		return validateNGOptions(r.order, kind, block[options:len(block)-4])
	}
	return nil
}

func validateNGOptions(order binary.ByteOrder, kind uint32, options []byte) error {
	for len(options) > 0 {
		if len(options) < 4 {
			return fmt.Errorf("truncated PCAPNG option header")
		}
		code, size := order.Uint16(options[:2]), int(order.Uint16(options[2:4]))
		options = options[4:]
		if code == 0 {
			if size != 0 {
				return fmt.Errorf("PCAPNG end-of-options must have zero length")
			}
			return nil
		}
		padded := (size + 3) &^ 3
		if padded > len(options) {
			return fmt.Errorf("PCAPNG option extends beyond its block")
		}
		if kind == 1 {
			switch code {
			case 9:
				if size != 1 {
					return fmt.Errorf("invalid PCAPNG timestamp resolution length")
				}
				exponent := options[0] & 0x7f
				if options[0]&0x80 != 0 && exponent > 63 || options[0]&0x80 == 0 && exponent > 19 {
					return fmt.Errorf("PCAPNG timestamp resolution exceeds decoder precision")
				}
			case 11:
				if size < 1 {
					return fmt.Errorf("PCAPNG capture filter is missing its type")
				}
			case 14:
				if size != 8 {
					return fmt.Errorf("invalid PCAPNG timestamp offset length")
				}
			}
		}
		if kind == 5 && code >= 2 && code <= 8 && size != 8 {
			return fmt.Errorf("invalid PCAPNG interface statistics option length")
		}
		options = options[padded:]
	}
	return nil
}
