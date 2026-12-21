package httpengine

import (
	"bytes"
	"fmt"
	"golang.org/x/net/http2/hpack"
)

// Case builds local/offline parser research artifacts for entries 24-28.
// Hostnames are reserved .test names. No network request is performed.
func Case(id, variant int) ([]byte, error) {
	if variant < 0 || variant > 10 {
		return nil, fmt.Errorf("HTTP case variant must be 0 through 10")
	}
	switch id {
	case 24:
		if variant >= 4 {
			cases := map[int]string{
				4: "GET / HTTP/1.1\r\nHost: endpoint.test\r\nX-Decoy-Host: decoy.test\r\n\r\n",
				5: "OPTIONS * HTTP/1.1\r\nHost: endpoint.test\r\n\r\n",
				6: "GET\t/\tHTTP/1.1\r\nHost:\tendpoint.test\r\n\r\n",
				7: "GET / HTTP/1.2\r\nHost: endpoint.test\r\n\r\n",
				8: "GET / HTTP/1.1\r\nHost: endpoint.test\r\n",
			}
			if value, ok := cases[variant]; ok {
				return []byte(value), nil
			}
		}
		if variant == 1 {
			return []byte("POST /baseline HTTP/1.1\r\nHost: endpoint.test\r\nContent-Length: 4\r\n\r\nTEST"), nil
		}
		if variant == 2 {
			return []byte("POST /differential HTTP/1.1\r\nHost: endpoint.test\r\nContent-Length: 4\r\nContent-Length: 8\r\n\r\nTESTTEST"), nil
		}
		if variant == 3 {
			return []byte("POST /differential HTTP/1.1\r\nHost: endpoint.test\r\nTransfer-Encoding: chunked\r\n\r\n4\r\nTEST\r\n0\r\n\r\n"), nil
		}
		return []byte("POST /differential HTTP/1.1\r\nHost: endpoint.test\r\nContent-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nGET /follow-up HTTP/1.1\r\nHost: endpoint.test\r\n\r\n"), nil
	case 25:
		if variant == 1 {
			return []byte("GET http://endpoint.test/ HTTP/1.1\r\nHost: endpoint.test\r\n\r\n"), nil
		}
		if variant == 2 {
			return []byte("GET http://%65ndpoint.test/research HTTP/1.1\r\nHost: header.test\r\n\r\n"), nil
		}
		if variant == 3 {
			return []byte("GET /research HTTP/1.1\r\nHost: endpoint.test\r\nHost: header.test\r\n\r\n"), nil
		}
		if variant == 4 {
			return []byte("GET http://endpoint.test/research HTTP/1.1\r\n\r\n"), nil
		}
		return []byte("GET http://uri.test/research HTTP/1.1\r\nHost: header.test\r\n\r\n"), nil
	case 26:
		if variant == 1 {
			return []byte("GET /baseline HTTP/1.0\r\nHost: endpoint.test\r\n\r\n"), nil
		}
		if variant == 2 {
			return []byte("GET http://endpoint.test/research HTTP/1.0\r\n\r\n"), nil
		}
		if variant == 3 {
			return []byte("GET /research HTTP/1.0\r\nHost: endpoint.test\r\nHost: decoy.test\r\n\r\n"), nil
		}
		if variant == 4 {
			return []byte("GET /research HTTP/1.0\r\n\r\n"), nil
		}
		return []byte("GET http://uri.test/research HTTP/1.0\r\nHost: header.test\r\n\r\n"), nil
	case 27:
		if variant == 1 {
			return []byte("GET / HTTP/1.1\r\nHost: endpoint.test\r\nConnection: Upgrade, HTTP2-Settings\r\nUpgrade: h2c\r\nHTTP2-Settings: AAMAAABk\r\n\r\n"), nil
		}
		if variant >= 2 {
			b, err := Case(27, 0)
			if err != nil {
				return nil, err
			}
			switch variant {
			case 2:
				return b[:10], nil
			case 3:
				return b[:len(b)-1], nil
			case 4:
				b[len(h2Preface)+8] = 1
			case 5:
				b[len(h2Preface)] = 1
			}
			return b, nil
		}
		var b bytes.Buffer
		encoder := hpack.NewEncoder(&b)
		for _, h := range []hpack.HeaderField{{Name: ":method", Value: "GET"}, {Name: ":scheme", Value: "http"}, {Name: ":path", Value: "/research"}, {Name: ":authority", Value: "endpoint.test"}} {
			if err := encoder.WriteField(h); err != nil {
				return nil, err
			}
		}
		payload := b.Bytes()
		out := append([]byte(h2Preface), 0, 0, 0, 4, 0, 0, 0, 0, 0)
		out = append(out, byte(len(payload)>>16), byte(len(payload)>>8), byte(len(payload)), 1, 5, 0, 0, 0, 1)
		out = append(out, payload...)
		return out, nil
	case 28:
		if variant == 1 {
			return []byte("GET /baseline HTTP/1.1\r\nHost: endpoint.test\r\n\r\n"), nil
		}
		variants := map[int]string{
			2:  "\r\nGET /delimiter HTTP/1.1\r\nHost: endpoint.test\r\n\r\n",
			3:  "GET /delimiter HTTP/1.1\r\nHost:\tendpoint.test\r\n\r\n",
			4:  "GET /delimiter HTTP/1.1\r\nHost: endpoint.test\r\nX-Research: first\r\n second\r\n\r\n",
			5:  "GET /delimiter HTTP/1.1\r\nHost : endpoint.test\r\n\r\n",
			6:  "GET\t/delimiter\tHTTP/1.1\r\nHost: endpoint.test\r\n\r\n",
			7:  "GET /delimiter HTTP/1.2\r\nHost: endpoint.test\r\n\r\n",
			8:  "GET /delimiter HTTP/1.1\r\nHost: endpoint.test\r\nX-Decoy-Host: decoy.test\r\n\r\n",
			9:  "OPTIONS\t*\tHTTP/1.1\r\nHost: endpoint.test\r\n\r\n",
			10: "GET /delimiter HTTP/1.1\rHost: endpoint.test\r\r",
		}
		if v, ok := variants[variant]; ok {
			return []byte(v), nil
		}
		return []byte("GET /delimiter HTTP/1.1\nHost: endpoint.test\n\n"), nil
	}
	return nil, fmt.Errorf("HTTP engine has no research case %d", id)
}
