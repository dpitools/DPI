package experiment

import (
	"bytes"
	"medodpi/internal/protocol/differential"
	"strings"
)

func init() { registerAdvanced(54, method54) }

func method54(c Config) (advancedArtifacts, error) {
	request := []byte("GET /host-boundary HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n\r\n")
	if c.Variant >= 10 {
		padding := c.Padding
		if padding == 0 {
			padding = 1024
		}
		pad := "X-Research-Padding: " + strings.Repeat("P", padding) + "\r\n"
		switch c.Variant {
		case 10, 19:
			request = []byte("GET /host-boundary HTTP/1.1\r\n" + pad + "Host: example.test\r\nConnection: close\r\n\r\n")
		case 11:
			request = []byte("GET /host-boundary HTTP/1.1\r\nHost: example.test\r\n" + pad + "Connection: close\r\n\r\n")
		case 12:
			request = bytes.Replace(request, []byte("Host:"), []byte("hOsT:"), 1)
		case 13:
			request = bytes.Replace(request, []byte("example.test"), []byte("ExAmPlE.TeSt"), 1)
		case 14:
			request = bytes.Replace(request, []byte("example.test"), []byte("example.test."), 1)
		case 15:
			request = bytes.Replace(request, []byte("Host: "), []byte("Host:    "), 1)
		case 16:
			request = bytes.Replace(request, []byte("Host: "), []byte("Host:\t"), 1)
		case 17:
			request = bytes.Replace(request, []byte("Host: example.test\r\n"), []byte("Host: example.test\r\nHost: conflicting.test\r\n"), 1)
		case 18:
			request = []byte("GET /host-boundary HTTP/1.1\r\nConnection: close\r\nHost: example.test\r\n\r\n")
		case 20:
			request = []byte("GET /host-boundary HTTP/1.1\r\n" + pad + "Host: example.test\r\n")
		}
	}
	if c.Input != "" {
		request = []byte(c.Input)
		c.Input = ""
	}
	split := bytes.Index(request, []byte("Host:")) + len("Host: exa")
	if c.SegmentSize > 0 {
		split = c.SegmentSize
	}
	if c.Variant == 0 {
		split = len(request)
	}
	if c.Variant == 1 {
		split = bytes.Index(request, []byte("Host:")) + 2
	}
	if c.Variant == 8 {
		split = bytes.Index(request, []byte("example.test")) + 1
	}
	if c.Variant == 9 {
		request = []byte("GET / HTTP/1.1\r\nHost: example.test\r\n")
	}
	if c.Variant == 19 {
		split = max(1, bytes.Index(bytes.ToLower(request), []byte("host:"))+8)
	}
	a, err := streamArtifact(c, request, max(1, split), true)
	if err != nil {
		return a, err
	}
	if c.Variant >= 10 {
		a.BaselineFrames, err = tcpFrames(defaults(c), []byte("GET /host-boundary HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n\r\n"), 1460)
		if err == nil {
			a.Baseline, err = fixturesPCAP(a.BaselineFrames)
		}
		if err != nil {
			return a, err
		}
	}
	observe := a.Observe
	a.Observe = func(r differential.Report) any {
		return map[string]any{"Method": 54, "SubtestID": c.Variant, "HostFieldOffset": bytes.Index(bytes.ToLower(request), []byte("host:")), "HeaderBytes": len(request), "PaddingBytes": c.Padding, "StreamAndHTTP": observe(r), "EndpointEvidence": "Actual backend Method/RequestTarget/Host are separate Endpoint fields; packet visibility is not request receipt"}
	}
	return a, nil
}
