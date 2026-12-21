// Package httpengine analyzes bounded, already reconstructed HTTP byte streams.
// It never sends traffic or claims acceptance by an endpoint.
package httpengine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"medodpi/internal/protocol/differential"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const MaxMessages = 64
const MaxHeaders = 256
const MaxHeaderBytes = 65536

type Report = differential.Result
type Header struct {
	Name, Value string
	Offset      int
}
type Message struct {
	Start, HeaderEnd, End                                                         int
	Kind, Version, Method, Target, URIHost, HeaderHost, Host, Framing, BodySHA256 string
	Status, BodyBytes, WireBodyBytes                                              int
	Headers                                                                       []Header
	DuplicateHeaders                                                              []string
	Persistent, UpgradeH2C                                                        bool
}
type Adapter struct{ Profile string }

func (a Adapter) Name() string     { return a.Profile }
func (a Adapter) Protocol() string { return "HTTP" }
func (a Adapter) Version() string  { return "1" }
func (a Adapter) Parse(ctx context.Context, b []byte) (Report, error) {
	if e := ctx.Err(); e != nil {
		return Report{}, e
	}
	return Analyze(b, a.Profile), nil
}
func Profiles() []differential.Profile {
	return []differential.Profile{
		{ID: "strict", Name: "Strict HTTP framing", Implementation: "MedoDPI native bounded parser", Version: "1", Standards: "RFC 9110/9112 conservative validation; rejects ambiguous framing", Framing: "TE+CL rejected; unique Host; CRLF required", HostRule: "absolute request-target authority, otherwise Host", Protocols: []string{"HTTP/1.0", "HTTP/1.1", "h2c"}, Limitations: "Offline directional stream; response-to-HEAD context is unavailable"},
		{ID: "reference", Name: "Go standard-library reference", Implementation: "net/http", Version: runtime.Version(), Standards: "Behavior of installed Go net/http parser", Framing: "Go ReadRequest/ReadResponse", HostRule: "Go Request.Host", Protocols: []string{"HTTP/1.0", "HTTP/1.1", "h2c"}, Limitations: "Endpoint results still require a separately observed server; HTTP/2 uses shared native frame parser"},
		{ID: "experimental-cl", Name: "Experimental Content-Length preference", Implementation: "MedoDPI configurable model", Version: "1", Standards: "Deliberately permissive research model", Framing: "Content-Length preferred to Transfer-Encoding; LF allowed", HostRule: "first Host header preferred", Experimental: true, Protocols: []string{"HTTP/1.0", "HTTP/1.1", "h2c"}, Limitations: "Not an ISP, proxy, or real backend replica"},
		{ID: "experimental-te", Name: "Experimental Transfer-Encoding preference", Implementation: "MedoDPI configurable model", Version: "1", Standards: "Deliberately permissive research model", Framing: "Transfer-Encoding preferred; LF allowed", HostRule: "first Host header preferred", Experimental: true, Protocols: []string{"HTTP/1.0", "HTTP/1.1", "h2c"}, Limitations: "Not an ISP, proxy, or real backend replica"},
	}
}
func Analyze(input []byte, profile string) Report {
	if profile == "" {
		profile = "strict"
	}
	if profile == "experimental" {
		profile = "experimental-cl"
	}
	r := differential.NewResult("HTTP", profile, "MedoDPI native bounded HTTP parser", len(input))
	if len(input) > differential.MaxInput {
		r.Error(0, "HTTP stream exceeds 1 MiB analysis bound")
		return r
	}
	known := false
	for _, p := range Profiles() {
		if p.ID == profile {
			known = true
			r.Implementation = p.Implementation
			r.Version = p.Version
		}
	}
	if !known {
		r.Error(0, "unknown HTTP parser profile")
		return r
	}
	if len(input) == 0 {
		r.Error(0, "empty HTTP input")
		return r
	}
	if bytes.HasPrefix(input, []byte(h2Preface)) {
		return analyzeH2(input, r)
	}
	if profile == "reference" {
		return reference(input, r)
	}
	messages := []Message{}
	pos := 0
	for pos < len(input) && len(messages) < MaxMessages {
		m, end, err := parseMessage(input, pos, profile)
		if err != nil {
			r.Error(end, err.Error())
			break
		}
		messages = append(messages, m)
		r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: "HTTP message", Start: pos, End: end})
		pos = end
		if m.Framing == "connection-close" {
			r.Warnings = append(r.Warnings, "Connection-close body is bounded by the supplied observation; actual endpoint EOF is not established")
		}
		if m.UpgradeH2C {
			r.Warnings = append(r.Warnings, "h2c upgrade requested; acceptance and later HTTP/2 bytes require response/stream context")
		}
		if end <= m.Start {
			r.Error(pos, "parser made no progress")
			break
		}
	}
	if len(messages) == MaxMessages && pos < len(input) {
		r.Error(pos, "HTTP message count exceeds bound")
	}
	r.Fields["Messages"] = messages
	r.Normalized = normalized(messages)
	r.Finish(pos, len(input))
	return r
}
func parseMessage(input []byte, start int, profile string) (Message, int, error) {
	m := Message{Start: start, Headers: []Header{}, DuplicateHeaders: []string{}}
	strict := profile == "strict"
	line, next, e := readLine(input, start, strict)
	if e != nil {
		return m, start, e
	}
	for _, c := range []byte(line) {
		if c < 32 && c != '\t' || c == 127 {
			return m, start, fmt.Errorf("invalid control byte in HTTP start line")
		}
	}
	parts := strings.Split(line, " ")
	if !strict {
		parts = strings.Fields(line)
	}
	if len(parts) < 3 {
		return m, start, fmt.Errorf("invalid HTTP start line")
	}
	if strings.HasPrefix(parts[0], "HTTP/") {
		m.Kind = "response"
		m.Version = parts[0]
		m.Status, e = strconv.Atoi(parts[1])
		if e != nil || len(parts[1]) != 3 || m.Status < 100 || m.Status > 999 {
			return m, start, fmt.Errorf("invalid response status")
		}
	} else {
		if len(parts) != 3 || !token(parts[0]) || parts[1] == "" {
			return m, start, fmt.Errorf("invalid HTTP request line")
		}
		m.Kind = "request"
		m.Method = parts[0]
		m.Target = parts[1]
		m.Version = parts[2]
		if m.Method == "CONNECT" {
			m.URIHost = m.Target
			if !validHost(m.Target) || !strings.Contains(m.Target, ":") {
				return m, start, fmt.Errorf("CONNECT requires authority-form host:port")
			}
		}
		u, err := url.ParseRequestURI(m.Target)
		if err != nil {
			return m, start, fmt.Errorf("invalid request target: %v", err)
		}
		if m.Method != "CONNECT" && u.IsAbs() {
			if u.Scheme != "http" && u.Scheme != "https" {
				return m, start, fmt.Errorf("unsupported absolute-URI scheme")
			}
			if u.Host == "" || u.User != nil {
				return m, start, fmt.Errorf("invalid absolute-URI authority")
			}
			m.URIHost = u.Host
		}
	}
	if m.Version != "HTTP/1.0" && m.Version != "HTTP/1.1" {
		return m, start, fmt.Errorf("unsupported HTTP version")
	}
	seen := map[string]int{}
	values := map[string][]string{}
	pos := next
	for {
		if pos-start > MaxHeaderBytes {
			return m, pos, fmt.Errorf("HTTP headers exceed 64 KiB")
		}
		line, end, e := readLine(input, pos, strict)
		if e != nil {
			return m, pos, e
		}
		if line == "" {
			pos = end
			break
		}
		if len(m.Headers) >= MaxHeaders {
			return m, pos, fmt.Errorf("HTTP header count exceeds bound")
		}
		colon := strings.IndexByte(line, ':')
		if colon < 1 {
			return m, pos, fmt.Errorf("header is missing colon")
		}
		name := line[:colon]
		if !strict {
			name = strings.TrimSpace(name)
		}
		if !token(name) {
			return m, pos, fmt.Errorf("invalid header field name or whitespace before colon")
		}
		value := strings.Trim(line[colon+1:], " \t")
		for _, c := range []byte(value) {
			if c < 32 && c != '\t' || c == 127 {
				return m, pos, fmt.Errorf("invalid header field control byte")
			}
		}
		lower := strings.ToLower(name)
		seen[lower]++
		values[lower] = append(values[lower], value)
		m.Headers = append(m.Headers, Header{name, value, pos})
		pos = end
	}
	for name, n := range seen {
		if n > 1 {
			m.DuplicateHeaders = append(m.DuplicateHeaders, name)
		}
	}
	sort.Strings(m.DuplicateHeaders)
	m.HeaderEnd = pos
	hosts := values["host"]
	if len(hosts) > 0 {
		m.HeaderHost = hosts[0]
	}
	if strict && m.Kind == "request" && (len(hosts) > 1 || m.Version == "HTTP/1.1" && len(hosts) != 1) {
		return m, pos, fmt.Errorf("HTTP/1.1 requires one Host; duplicate Host is invalid")
	}
	if strict && m.Kind == "request" && len(hosts) == 1 && !validHost(hosts[0]) {
		return m, pos, fmt.Errorf("invalid Host authority")
	}
	m.Host = m.URIHost
	if m.Host == "" || !strict {
		m.Host = m.HeaderHost
	}
	if m.Method == "CONNECT" && m.Host == "" {
		m.Host = m.Target
	}
	connection := strings.ToLower(strings.Join(values["connection"], ","))
	m.Persistent = m.Version == "HTTP/1.1" && !hasToken(connection, "close") || m.Version == "HTTP/1.0" && hasToken(connection, "keep-alive")
	m.UpgradeH2C = hasToken(connection, "upgrade") && strings.EqualFold(strings.Join(values["upgrade"], ","), "h2c")
	cls := values["content-length"]
	tes := values["transfer-encoding"]
	hasCL, hasTE := len(cls) > 0, len(tes) > 0
	if strict && hasCL && hasTE {
		return m, pos, fmt.Errorf("ambiguous framing: both Transfer-Encoding and Content-Length")
	}
	bodyStart := pos
	var decodedBody []byte
	if m.Kind == "response" && (m.Status < 200 || m.Status == 204 || m.Status == 304) {
		m.Framing = "no-body status"
	} else if hasTE && !(profile == "experimental-cl" && hasCL) {
		coding := strings.ToLower(strings.Join(tes, ","))
		codings := strings.Split(coding, ",")
		for i := range codings {
			codings[i] = strings.TrimSpace(codings[i])
		}
		if len(codings) == 0 || codings[len(codings)-1] != "chunked" {
			return m, pos, fmt.Errorf("unsupported Transfer-Encoding framing")
		}
		for i, c := range codings {
			if c == "" || c == "chunked" && i != len(codings)-1 {
				return m, pos, fmt.Errorf("invalid or repeated chunked coding")
			}
		}
		pos, decodedBody, e = parseChunks(input, pos, strict)
		if e != nil {
			return m, pos, e
		}
		m.Framing = "chunked"
	} else if hasCL {
		lengths := []int{}
		for _, value := range cls {
			for _, part := range strings.Split(value, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					return m, pos, fmt.Errorf("empty Content-Length")
				}
				for _, c := range part {
					if c < '0' || c > '9' {
						return m, pos, fmt.Errorf("invalid Content-Length")
					}
				}
				n, err := strconv.ParseUint(part, 10, 31)
				if err != nil || n > uint64(len(input)-pos) {
					return m, pos, fmt.Errorf("body length exceeds available input")
				}
				lengths = append(lengths, int(n))
			}
		}
		if strict {
			for _, n := range lengths {
				if n != lengths[0] {
					return m, pos, fmt.Errorf("conflicting Content-Length values")
				}
			}
		}
		pos += lengths[0]
		m.Framing = "content-length"
	} else if m.Kind == "response" {
		pos = len(input)
		m.Persistent = false
		m.Framing = "connection-close" // Directional trace end is not proof of actual connection close.
	} else {
		m.Framing = "no-body request"
	}
	m.End = pos
	m.WireBodyBytes = pos - bodyStart
	if decodedBody == nil {
		decodedBody = input[bodyStart:pos]
	}
	m.BodyBytes = len(decodedBody)
	sum := sha256.Sum256(decodedBody)
	m.BodySHA256 = hex.EncodeToString(sum[:])
	return m, pos, nil
}
func readLine(input []byte, pos int, strict bool) (string, int, error) {
	if pos < 0 || pos >= len(input) {
		return "", pos, fmt.Errorf("incomplete HTTP line")
	}
	at := bytes.IndexByte(input[pos:], '\n')
	if at < 0 {
		return "", pos, fmt.Errorf("incomplete HTTP line")
	}
	end := pos + at
	if end-pos > MaxHeaderBytes {
		return "", pos, fmt.Errorf("HTTP line exceeds bound")
	}
	if end > pos && input[end-1] == '\r' {
		return string(input[pos : end-1]), end + 1, nil
	}
	if strict {
		return "", pos, fmt.Errorf("bare LF is not accepted by strict CRLF profile")
	}
	return string(input[pos:end]), end + 1, nil
}
func parseChunks(input []byte, pos int, strict bool) (int, []byte, error) {
	decoded := []byte{}
	for count := 0; count < 8192; count++ {
		line, end, e := readLine(input, pos, strict)
		if e != nil {
			return pos, nil, e
		}
		pieces := strings.SplitN(line, ";", 2)
		size := pieces[0]
		if len(pieces) > 1 && strict && !validChunkExtensions(pieces[1]) {
			return pos, nil, fmt.Errorf("invalid chunk extension")
		}
		if size == "" || strings.TrimSpace(size) != size {
			return pos, nil, fmt.Errorf("invalid chunk size")
		}
		for _, c := range size {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return pos, nil, fmt.Errorf("invalid chunk size")
			}
		}
		n, e := strconv.ParseUint(size, 16, 31)
		if e != nil {
			return pos, nil, fmt.Errorf("invalid chunk size")
		}
		pos = end
		if n == 0 {
			for trailers := 0; trailers <= MaxHeaders; trailers++ {
				line, end, e = readLine(input, pos, strict)
				if e != nil {
					return pos, nil, e
				}
				pos = end
				if line == "" {
					return pos, decoded, nil
				}
				colon := strings.IndexByte(line, ':')
				if colon < 1 || !token(line[:colon]) {
					return pos, nil, fmt.Errorf("invalid chunk trailer")
				}
				for _, c := range []byte(line[colon+1:]) {
					if c < 32 && c != '\t' || c == 127 {
						return pos, nil, fmt.Errorf("invalid trailer field control byte")
					}
				}
				name := strings.ToLower(line[:colon])
				if name == "content-length" || name == "transfer-encoding" || name == "host" {
					return pos, nil, fmt.Errorf("forbidden framing/routing trailer")
				}
			}
			return pos, nil, fmt.Errorf("trailer count exceeds bound")
		}
		if n > uint64(len(input)-pos) {
			return pos, nil, fmt.Errorf("truncated chunk body")
		}
		decoded = append(decoded, input[pos:pos+int(n)]...)
		pos += int(n)
		line, end, e = readLine(input, pos, strict)
		if e != nil || line != "" {
			return pos, nil, fmt.Errorf("missing chunk terminator")
		}
		pos = end
	}
	return pos, nil, fmt.Errorf("chunk count exceeds bound")
}
func token(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))) {
			return false
		}
	}
	return true
}
func hasToken(s, want string) bool {
	for _, v := range strings.Split(s, ",") {
		if strings.TrimSpace(v) == want {
			return true
		}
	}
	return false
}
func validHost(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t/\\?#@,") {
		return false
	}
	u, e := url.Parse("http://" + s)
	return e == nil && u.Host == s && u.Hostname() != ""
}
func reference(input []byte, r Report) Report {
	messages := []Message{}
	reader := bytes.NewReader(input)
	buffer := bufio.NewReader(reader)
	pos := 0
	for pos < len(input) && len(messages) < MaxMessages {
		m := Message{Start: pos, Headers: []Header{}, DuplicateHeaders: []string{}}
		if e := referenceHeaderBounds(input, pos); e != nil {
			r.Error(pos, e.Error())
			break
		}
		var body io.ReadCloser
		var err error
		if bytes.HasPrefix(input[pos:], []byte("HTTP/")) {
			var response *http.Response
			response, err = http.ReadResponse(buffer, nil)
			if err == nil {
				m.Kind = "response"
				m.Version = response.Proto
				m.Status = response.StatusCode
				m.Persistent = !response.Close
				m.Headers = referenceHeaders(response.Header)
				body = response.Body
				m.Framing = referenceFraming(response.TransferEncoding, response.ContentLength)
				if response.StatusCode < 200 || response.StatusCode == 204 || response.StatusCode == 304 {
					m.Framing = "no-body status"
				}
			}
		} else {
			var request *http.Request
			request, err = http.ReadRequest(buffer)
			if err == nil {
				m.Kind = "request"
				m.Version = request.Proto
				m.Method = request.Method
				m.Target = request.RequestURI
				m.Host = request.Host
				m.HeaderHost = request.Host
				if request.URL.IsAbs() {
					m.URIHost = request.URL.Host
				}
				m.Persistent = !request.Close
				m.Headers = referenceHeaders(request.Header)
				body = request.Body
				m.Framing = referenceFraming(request.TransferEncoding, request.ContentLength)
				if len(request.TransferEncoding) == 0 && request.Header.Get("Content-Length") == "" {
					m.Framing = "no-body request"
				}
				m.UpgradeH2C = strings.EqualFold(request.Header.Get("Upgrade"), "h2c")
			}
		}
		if err != nil {
			r.Error(pos, err.Error())
			break
		}
		m.HeaderEnd = len(input) - reader.Len() - buffer.Buffered()
		b, readErr := io.ReadAll(io.LimitReader(body, differential.MaxInput+1))
		_ = body.Close()
		if readErr != nil {
			r.Error(m.HeaderEnd, readErr.Error())
			break
		}
		if len(b) > differential.MaxInput {
			r.Error(m.HeaderEnd, "HTTP body exceeds bound")
			break
		}
		end := len(input) - reader.Len() - buffer.Buffered()
		if end <= pos {
			r.Error(pos, "reference parser made no progress")
			break
		}
		m.End = end
		m.WireBodyBytes = end - m.HeaderEnd
		m.BodyBytes = len(b)
		sum := sha256.Sum256(b)
		m.BodySHA256 = hex.EncodeToString(sum[:])
		counts := map[string]int{}
		for _, h := range m.Headers {
			counts[strings.ToLower(h.Name)]++
		}
		for name, n := range counts {
			if n > 1 {
				m.DuplicateHeaders = append(m.DuplicateHeaders, name)
			}
		}
		sort.Strings(m.DuplicateHeaders)
		messages = append(messages, m)
		r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: "HTTP message", Start: pos, End: end})
		pos = end
	}
	if len(messages) == MaxMessages && pos < len(input) {
		r.Error(pos, "HTTP message count exceeds bound")
	}
	r.Fields["Messages"] = messages
	r.Warnings = append(r.Warnings, "Reference normalizes header order and values; raw original bytes remain in the artifact")
	r.Normalized = normalized(messages)
	r.Finish(pos, len(input))
	return r
}
func referenceHeaders(h http.Header) []Header {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []Header{}
	for _, k := range keys {
		for _, v := range h[k] {
			out = append(out, Header{k, v, -1})
		}
	}
	return out
}
func referenceFraming(te []string, cl int64) string {
	if len(te) > 0 {
		return strings.Join(te, ",")
	}
	if cl >= 0 {
		return "content-length"
	}
	return "connection-close"
}

func normalized(messages []Message) any {
	out := make([]any, 0, len(messages))
	for _, m := range messages {
		headers := map[string][]string{}
		for _, h := range m.Headers {
			key := strings.ToLower(h.Name)
			if key == "host" || key == "content-length" || key == "transfer-encoding" {
				continue
			}
			headers[key] = append(headers[key], h.Value)
		}
		out = append(out, map[string]any{"Start": m.Start, "HeaderEnd": m.HeaderEnd, "End": m.End, "Kind": m.Kind, "Version": m.Version, "Method": m.Method, "Target": m.Target, "Status": m.Status, "Host": m.Host, "Framing": m.Framing, "BodyBytes": m.BodyBytes, "BodySHA256": m.BodySHA256, "Headers": headers, "Persistent": m.Persistent, "UpgradeH2C": m.UpgradeH2C})
	}
	return map[string]any{"Messages": out}
}

func validChunkExtensions(s string) bool {
	for {
		s = strings.TrimLeft(s, " \t")
		end := 0
		for end < len(s) && s[end] != '=' && s[end] != ';' && s[end] != ' ' && s[end] != '\t' {
			end++
		}
		if !token(s[:end]) {
			return false
		}
		s = strings.TrimLeft(s[end:], " \t")
		if len(s) > 0 && s[0] == '=' {
			s = strings.TrimLeft(s[1:], " \t")
			if s == "" {
				return false
			}
			if s[0] == '"' {
				s = s[1:]
				closed := false
				for len(s) > 0 {
					c := s[0]
					s = s[1:]
					if c == '"' {
						closed = true
						break
					}
					if c == '\\' {
						if len(s) == 0 {
							return false
						}
						c = s[0]
						s = s[1:]
					}
					if c < 32 && c != '\t' || c == 127 {
						return false
					}
				}
				if !closed {
					return false
				}
			} else {
				end = 0
				for end < len(s) && s[end] != ';' && s[end] != ' ' && s[end] != '\t' {
					end++
				}
				if !token(s[:end]) {
					return false
				}
				s = s[end:]
			}
			s = strings.TrimLeft(s, " \t")
		}
		if s == "" {
			return true
		}
		if s[0] != ';' {
			return false
		}
		s = s[1:]
		if s == "" {
			return false
		}
	}
}

func referenceHeaderBounds(input []byte, start int) error {
	pos := start
	for count := 0; count <= MaxHeaders+1; count++ {
		line, next, e := readLine(input, pos, false)
		if e != nil {
			return e
		}
		if next-start > MaxHeaderBytes {
			return fmt.Errorf("HTTP headers exceed 64 KiB")
		}
		if count > 0 && line == "" {
			return nil
		}
		pos = next
	}
	return fmt.Errorf("HTTP header count exceeds bound")
}
