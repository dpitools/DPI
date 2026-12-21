package packet

import "fmt"

// TCPOption preserves ordering, wire bytes, absolute offset and independent
// known-kind length validation. Generic framing is bounded by the TCP header.
type TCPOption struct {
	Kind, Offset, Length int
	Data                 []byte
	Valid                bool
}
type FastOpenOption struct {
	Cookie []byte
	Valid  bool
	State  string
}

func ParseTCPOptions(raw []byte, base int) ([]TCPOption, []string) {
	options := []TCPOption{}
	errors := []string{}
	seen := map[int]bool{}
	for pos := 0; pos < len(raw); {
		kind := int(raw[pos])
		n := 1
		if kind > 1 {
			if len(raw)-pos < 2 {
				errors = append(errors, "truncated TCP option length")
				break
			}
			n = int(raw[pos+1])
			if n < 2 || n > len(raw)-pos {
				errors = append(errors, fmt.Sprintf("TCP option %d exceeds header boundary", kind))
				break
			}
		}
		o := TCPOption{Kind: kind, Offset: base + pos, Length: n, Valid: true, Data: []byte{}}
		if kind > 1 {
			o.Data = append(o.Data, raw[pos+2:pos+n]...)
		}
		invalid := (kind == 2 && n != 4) || (kind == 3 && n != 3) || (kind == 4 && n != 2) || (kind == 8 && n != 10) || (kind == 34 && n != 2 && (n < 6 || n > 18))
		if invalid {
			o.Valid = false
			errors = append(errors, fmt.Sprintf("invalid length %d for TCP option %d", n, kind))
		}
		if (kind == 2 || kind == 3 || kind == 8 || kind == 34) && seen[kind] {
			o.Valid = false
			errors = append(errors, fmt.Sprintf("duplicate TCP option %d", kind))
		}
		seen[kind] = true
		options = append(options, o)
		pos += n
		if kind == 0 {
			for _, b := range raw[pos:] {
				if b != 0 {
					errors = append(errors, "nonzero TCP padding after EOL")
					break
				}
			}
			break
		}
	}
	return options, errors
}
