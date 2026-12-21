package displayfilter

import (
	"fmt"
	"medodpi/internal/packet"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
)

type Predicate func(*packet.Packet) bool
type token struct {
	value  string
	quoted bool
}
type parser struct {
	tokens     []token
	pos, depth int
}

func Compile(expr string) (Predicate, error) {
	if len(expr) > 4096 {
		return nil, fmt.Errorf("display filter exceeds 4096-character bound")
	}
	if strings.TrimSpace(expr) == "" {
		return func(*packet.Packet) bool { return true }, nil
	}
	tokens, e := lex(expr)
	if e != nil {
		return nil, e
	}
	p := parser{tokens: tokens}
	f, e := p.or()
	if e == nil && p.pos != len(tokens) {
		e = fmt.Errorf("unexpected filter token %q", tokens[p.pos].value)
	}
	return f, e
}
func lex(s string) ([]token, error) {
	out := []token{}
	for i := 0; i < len(s); {
		if unicode.IsSpace(rune(s[i])) {
			i++
			continue
		}
		c := s[i]
		if c == '\'' || c == '"' {
			quote := c
			i++
			var b strings.Builder
			closed := false
			for i < len(s) {
				if s[i] == quote {
					i++
					closed = true
					break
				}
				if s[i] == '\\' {
					i++
					if i == len(s) {
						break
					}
				}
				b.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated quoted filter value")
			}
			out = append(out, token{b.String(), true})
			continue
		}
		if strings.ContainsRune("()!&|=", rune(c)) {
			value := string(c)
			i++
			if i < len(s) && ((c == '!' || c == '=') && s[i] == '=' || c == '&' && s[i] == '&' || c == '|' && s[i] == '|') {
				value += string(s[i])
				i++
			}
			if value == "=" || value == "&" || value == "|" {
				return nil, fmt.Errorf("invalid operator %q", value)
			}
			out = append(out, token{value: value})
			continue
		}
		start := i
		for i < len(s) && !unicode.IsSpace(rune(s[i])) && !strings.ContainsRune("()!&|=\"'", rune(s[i])) {
			i++
		}
		out = append(out, token{value: s[start:i]})
	}
	return out, nil
}
func (p *parser) take(values ...string) bool {
	if p.pos == len(p.tokens) || p.tokens[p.pos].quoted {
		return false
	}
	for _, v := range values {
		if p.tokens[p.pos].value == v {
			p.pos++
			return true
		}
	}
	return false
}
func (p *parser) or() (Predicate, error) {
	a, e := p.and()
	if e != nil {
		return nil, e
	}
	for p.take("or", "||") {
		b, e := p.and()
		if e != nil {
			return nil, e
		}
		left := a
		a = func(x *packet.Packet) bool { return left(x) || b(x) }
	}
	return a, nil
}
func (p *parser) and() (Predicate, error) {
	a, e := p.unary()
	if e != nil {
		return nil, e
	}
	for p.take("and", "&&") {
		b, e := p.unary()
		if e != nil {
			return nil, e
		}
		left := a
		a = func(x *packet.Packet) bool { return left(x) && b(x) }
	}
	return a, nil
}
func (p *parser) unary() (Predicate, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 64 {
		return nil, fmt.Errorf("filter nesting exceeds 64")
	}
	if p.take("!", "not") {
		f, e := p.unary()
		if e != nil {
			return nil, e
		}
		return func(x *packet.Packet) bool { return !f(x) }, nil
	}
	if p.take("(") {
		f, e := p.or()
		if e != nil {
			return nil, e
		}
		if !p.take(")") {
			return nil, fmt.Errorf("unclosed filter parentheses")
		}
		return f, nil
	}
	if p.pos >= len(p.tokens) {
		return nil, fmt.Errorf("missing filter expression")
	}
	field := p.tokens[p.pos]
	p.pos++
	if field.quoted || field.value == ")" || field.value == "or" || field.value == "and" {
		return nil, fmt.Errorf("expected field")
	}
	op := ""
	if p.take("==") {
		op = "=="
	} else if p.take("!=") {
		op = "!="
	}
	if op == "" {
		return existence(field.value)
	}
	if p.pos >= len(p.tokens) {
		return nil, fmt.Errorf("missing comparison value")
	}
	v := p.tokens[p.pos]
	p.pos++
	return compare(field.value, op, v.value)
}
func isTCP(p *packet.Packet) bool { return p.HeaderLength > 0 || p.Transport == "TCP" }
func isUDP(p *packet.Packet) bool {
	return p.Transport == "UDP" || p.Transport == "" && p.HeaderLength == 0 && (p.Protocol == "UDP" || p.SrcPort > 0)
}
func existence(field string) (Predicate, error) {
	switch field {
	case "tcp":
		return isTCP, nil
	case "udp":
		return isUDP, nil
	case "ip":
		return func(p *packet.Packet) bool { a, e := netip.ParseAddr(p.Source); return e == nil && a.Is4() }, nil
	case "ipv6":
		return func(p *packet.Packet) bool { a, e := netip.ParseAddr(p.Source); return e == nil && a.Is6() }, nil
	case "tcp.analysis.retransmission":
		return func(p *packet.Packet) bool {
			for _, a := range p.Analysis {
				if strings.HasPrefix(a, "retransmission") {
					return true
				}
			}
			return false
		}, nil
	case "dns.qry.name":
		return func(p *packet.Packet) bool { return len(p.DNSQuestions) > 0 }, nil
	}
	for _, name := range []string{"dns", "tls", "http", "quic", "arp", "icmp", "icmpv6", "ssh", "dhcp", "stun"} {
		if field == name {
			return func(p *packet.Packet) bool { return strings.EqualFold(p.Protocol, name) }, nil
		}
	}
	return nil, fmt.Errorf("field %q requires optional TShark", field)
}
func compare(field, op, value string) (Predicate, error) {
	invert := op == "!="
	test := func(present, matched bool) bool { return present && matched != invert }
	switch field {
	case "ip.addr", "ipv6.addr", "ip.src", "ip.dst", "ipv6.src", "ipv6.dst":
		want, e := netip.ParseAddr(value)
		if e != nil {
			return nil, fmt.Errorf("invalid IP address")
		}
		v6 := strings.HasPrefix(field, "ipv6")
		if want.Is6() != v6 {
			return nil, fmt.Errorf("address family does not match field")
		}
		return func(p *packet.Packet) bool {
			a, e := netip.ParseAddr(p.Source)
			if e != nil || a.Is6() != v6 {
				return false
			}
			b, _ := netip.ParseAddr(p.Destination)
			matched := a == want || b == want
			if strings.HasSuffix(field, "src") {
				matched = a == want
			}
			if strings.HasSuffix(field, "dst") {
				matched = b == want
			}
			return test(true, matched)
		}, nil
	case "tcp.port", "udp.port", "tcp.srcport", "tcp.dstport", "udp.srcport", "udp.dstport":
		n, e := strconv.ParseUint(value, 10, 16)
		if e != nil {
			return nil, fmt.Errorf("invalid port")
		}
		return func(p *packet.Packet) bool {
			present := isTCP(p)
			if strings.HasPrefix(field, "udp") {
				present = isUDP(p)
			}
			matched := p.SrcPort == uint16(n) || p.DstPort == uint16(n)
			if strings.HasSuffix(field, "srcport") {
				matched = p.SrcPort == uint16(n)
			}
			if strings.HasSuffix(field, "dstport") {
				matched = p.DstPort == uint16(n)
			}
			return test(present, matched)
		}, nil
	case "tcp.flags.syn", "tcp.flags.ack", "tcp.flags.reset", "tcp.flags.fin":
		if value != "0" && value != "1" {
			return nil, fmt.Errorf("flag value must be 0 or 1")
		}
		flag := map[string]string{"tcp.flags.syn": "S", "tcp.flags.ack": "A", "tcp.flags.reset": "R", "tcp.flags.fin": "F"}[field]
		return func(p *packet.Packet) bool { return test(isTCP(p), strings.Contains(p.Flags, flag) == (value == "1")) }, nil
	case "dns.qry.name":
		return func(p *packet.Packet) bool {
			found := false
			for _, name := range p.DNSQuestions {
				if strings.EqualFold(name, value) {
					found = true
				}
			}
			return test(len(p.DNSQuestions) > 0, found)
		}, nil
	}
	return nil, fmt.Errorf("field %q requires optional TShark", field)
}
