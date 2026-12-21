package experiment

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// BrowserHTTPPlan retains an actual cleartext browser request and its bounded
// transformation. HTTPS inside CONNECT is opaque to this adapter.
type BrowserHTTPPlan struct {
	Method, Variant                 int
	Original, Candidate             []byte
	OriginalSHA256, CandidateSHA256 string
	WriteLengths                    []int
}

func BrowserHTTPMethod(id int) bool { return id >= 24 && id <= 28 || id == 54 }

func BrowserHTTPMethodRequirements(c Config) []string {
	supported := false
	switch c.Method {
	case 24:
		supported = c.Variant == 1 || c.Variant == 3 || c.Variant == 4 || c.Variant == 5
	case 25:
		supported = c.Variant == 1
	case 26:
		supported = c.Variant == 1 || c.Variant == 2 || c.Variant == 4
	case 28:
		supported = c.Variant >= 0 && c.Variant <= 3 || c.Variant == 8
	case 54:
		switch c.Variant {
		case 0, 1, 8, 10, 11, 12, 13, 14, 15, 16, 18, 19:
			supported = true
		}
	case 27:
		supported = c.Variant == 0
	default:
		return []string{"method is not a cleartext browser HTTP operation"}
	}
	if !supported {
		return []string{"this HTTP variant needs ambiguous authority/framing, incomplete data, or packet interception; the cleartext request adapter supports complete requests to one destination"}
	}
	return nil
}

func CalculateBrowserHTTP(c Config, request *http.Request) (BrowserHTTPPlan, error) {
	p := BrowserHTTPPlan{Method: c.Method, Variant: c.Variant}
	if missing := BrowserHTTPMethodRequirements(c); len(missing) != 0 {
		return p, fmt.Errorf("%s", missing[0])
	}
	if request == nil || request.URL == nil || request.URL.Scheme != "http" || request.URL.Host == "" || request.URL.User != nil || request.URL.Fragment != "" {
		return p, fmt.Errorf("cleartext browser adapter needs an absolute http:// request without credentials or fragment")
	}
	if request.Method != "GET" && request.Method != "HEAD" {
		return p, fmt.Errorf("cleartext browser adapter supports bodyless GET and HEAD requests")
	}
	if request.ContentLength != 0 || len(request.TransferEncoding) != 0 || request.Header.Get("Transfer-Encoding") != "" || len(request.Trailer) != 0 || request.Body != nil && request.Body != http.NoBody {
		return p, fmt.Errorf("body, transfer coding and trailers are unavailable in this browser HTTP adapter")
	}
	normHTTPAuthority := func(host string) string {
		u, err := url.Parse("http://" + host)
		if err != nil || u.Hostname() == "" || u.Host != host {
			return strings.ToLower(host)
		}
		port := u.Port()
		if port == "" {
			port = "80"
		}
		return strings.ToLower(u.Hostname()) + ":" + port
	}
	if normHTTPAuthority(request.Host) != normHTTPAuthority(request.URL.Host) || len(request.Header.Values("Host")) != 0 {
		return p, fmt.Errorf("browser request authority must match its destination")
	}
	r := request.Clone(request.Context())
	r.URL = new(url.URL)
	*r.URL = *request.URL
	r.RequestURI, r.Body, r.GetBody, r.Close = "", nil, nil, true
	for _, value := range r.Header.Values("Connection") {
		for _, token := range strings.Split(value, ",") {
			if token = strings.TrimSpace(token); token != "" {
				r.Header.Del(token)
			}
		}
	}
	for _, name := range []string{"Proxy-Authorization", "Proxy-Connection", "Connection", "Keep-Alive", "TE", "Trailer", "Upgrade", "Content-Length", "Transfer-Encoding"} {
		r.Header.Del(name)
	}
	var original bytes.Buffer
	if err := r.Write(&original); err != nil {
		return p, err
	}
	p.Original = append([]byte(nil), original.Bytes()...)
	p.OriginalSHA256 = hashBytes(p.Original)
	wire := append([]byte(nil), p.Original...)
	end := bytes.Index(wire, []byte("\r\n\r\n"))
	if end < 0 || end+4 != len(wire) || len(wire) > 65536 {
		return p, fmt.Errorf("browser HTTP header block is incomplete or exceeds 64 KiB")
	}
	hostLine := []byte("Host: " + r.Host + "\r\n")
	if bytes.Count(wire, hostLine) != 1 {
		return p, fmt.Errorf("browser HTTP request needs exactly one matching Host field")
	}
	insertHeader := func(header string) {
		at := bytes.Index(wire, []byte("\r\n\r\n")) + 2
		wire = append(append(append([]byte(nil), wire[:at]...), []byte(header+"\r\n")...), wire[at:]...)
	}
	setRequestLine := func(method, target, version string) {
		at := bytes.Index(wire, []byte("\r\n"))
		wire = append([]byte(method+" "+target+" "+version), wire[at:]...)
	}
	split := 0
	switch c.Method {
	case 27:
		var block bytes.Buffer
		enc := hpack.NewEncoder(&block)
		for _, field := range []hpack.HeaderField{{Name: ":method", Value: r.Method}, {Name: ":scheme", Value: "http"}, {Name: ":authority", Value: r.Host}, {Name: ":path", Value: r.URL.RequestURI()}} {
			if err := enc.WriteField(field); err != nil {
				return p, err
			}
		}
		names := make([]string, 0, len(r.Header))
		for name := range r.Header {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			for _, value := range r.Header.Values(name) {
				if err := enc.WriteField(hpack.HeaderField{Name: strings.ToLower(name), Value: value, Sensitive: strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Cookie")}); err != nil {
					return p, err
				}
			}
		}
		var framed bytes.Buffer
		framed.WriteString(http2.ClientPreface)
		framer := http2.NewFramer(&framed, nil)
		if err := framer.WriteSettings(http2.Setting{ID: http2.SettingEnablePush, Val: 0}); err != nil {
			return p, err
		}
		// The peer has not advertised settings yet, so each frame must fit
		// the initial 16 KiB limit, even when the header block is larger.
		const maxFrame = 16384
		headerBlock := block.Bytes()
		n := min(len(headerBlock), maxFrame)
		if err := framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headerBlock[:n], EndStream: true, EndHeaders: n == len(headerBlock)}); err != nil {
			return p, err
		}
		headerBlock = headerBlock[n:]
		for len(headerBlock) > 0 {
			n = min(len(headerBlock), maxFrame)
			if err := framer.WriteContinuation(1, n == len(headerBlock), headerBlock[:n]); err != nil {
				return p, err
			}
			headerBlock = headerBlock[n:]
		}
		wire = framed.Bytes()
	case 24:
		switch c.Variant {
		case 1:
			insertHeader("Content-Length: 0")
		case 3:
			insertHeader("Transfer-Encoding: chunked")
			wire = append(wire, []byte("0\r\n\r\n")...)
		case 4:
			insertHeader("X-Decoy-Host: decoy.test")
		case 5:
			setRequestLine("OPTIONS", "*", "HTTP/1.1")
		}
	case 25:
		setRequestLine(r.Method, r.URL.String(), "HTTP/1.1")
	case 26:
		target := r.URL.RequestURI()
		if c.Variant == 2 {
			target = r.URL.String()
		}
		setRequestLine(r.Method, target, "HTTP/1.0")
		if c.Variant == 2 || c.Variant == 4 {
			wire = bytes.Replace(wire, hostLine, nil, 1)
		}
	case 28:
		switch c.Variant {
		case 0:
			wire = bytes.ReplaceAll(wire, []byte("\r\n"), []byte("\n"))
		case 2:
			wire = append([]byte("\r\n"), wire...)
		case 3:
			wire = bytes.Replace(wire, hostLine, []byte("Host:\t"+r.Host+"\r\n"), 1)
		case 8:
			insertHeader("X-Decoy-Host: decoy.test")
		}
	case 54:
		padding := c.Padding
		if padding == 0 {
			padding = 1024
		}
		if padding < 0 || padding > 32768 {
			return p, fmt.Errorf("HTTP browser padding must be 0 through 32768 bytes")
		}
		pad := []byte("X-Research-Padding: " + strings.Repeat("P", padding) + "\r\n")
		switch c.Variant {
		case 10, 19:
			wire = bytes.Replace(wire, hostLine, append(pad, hostLine...), 1)
		case 11:
			wire = bytes.Replace(wire, hostLine, append(append([]byte(nil), hostLine...), pad...), 1)
		case 12:
			wire = bytes.Replace(wire, hostLine, []byte("hOsT: "+r.Host+"\r\n"), 1)
		case 13:
			wire = bytes.Replace(wire, hostLine, []byte("Host: "+strings.ToUpper(r.Host)+"\r\n"), 1)
		case 14:
			if r.URL.Port() != "" || strings.Contains(r.URL.Hostname(), ":") {
				return p, fmt.Errorf("trailing-dot variant needs a DNS hostname without an explicit port")
			}
			wire = bytes.Replace(wire, hostLine, []byte("Host: "+r.Host+".\r\n"), 1)
		case 15:
			wire = bytes.Replace(wire, hostLine, []byte("Host:    "+r.Host+"\r\n"), 1)
		case 16:
			wire = bytes.Replace(wire, hostLine, []byte("Host:\t"+r.Host+"\r\n"), 1)
		case 18:
			wire = bytes.Replace(wire, hostLine, nil, 1)
			insertHeader(strings.TrimSuffix(string(hostLine), "\r\n"))
		}
		hostAt := bytes.Index(bytes.ToLower(wire), []byte("\r\nhost:")) + 2
		switch c.Variant {
		case 1:
			split = hostAt + 2
		case 8, 19:
			split = hostAt + len("Host: ") + 1
		}
	}
	if len(wire) > 65536 {
		return p, fmt.Errorf("transformed HTTP request exceeds 64 KiB")
	}
	p.Candidate, p.CandidateSHA256 = wire, hashBytes(wire)
	p.WriteLengths = []int{len(wire)}
	if split > 0 && split < len(wire) {
		p.WriteLengths = []int{split, len(wire) - split}
	}
	return p, nil
}

func ValidateBrowserHTTP(c Config, request *http.Request, p BrowserHTTPPlan) error {
	expected, err := CalculateBrowserHTTP(c, request)
	if err != nil {
		return err
	}
	if p.Method != c.Method || p.Variant != c.Variant || !bytes.Equal(p.Original, expected.Original) || !bytes.Equal(p.Candidate, expected.Candidate) || p.OriginalSHA256 != expected.OriginalSHA256 || p.CandidateSHA256 != expected.CandidateSHA256 || len(p.WriteLengths) != len(expected.WriteLengths) {
		return fmt.Errorf("browser HTTP plan differs from its actual request and selected operation")
	}
	for i, n := range expected.WriteLengths {
		if p.WriteLengths[i] != n {
			return fmt.Errorf("browser HTTP write boundaries differ from the selected operation")
		}
	}
	return nil
}
