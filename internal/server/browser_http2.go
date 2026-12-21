package server

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// relayBrowserH2Response bridges a bounded, single-stream h2c response to HTTP/1.
// Acknowledgements and flow-control updates let the real upstream session run.
func relayBrowserH2Response(dst io.Writer, upstream net.Conn, req *http.Request) error {
	framer := http2.NewFramer(upstream, upstream)
	framer.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	framer.MaxHeaderListSize = 65536
	var body bytes.Buffer
	var response *http.Response
	ended := false
	for frames := 0; frames < 65536; frames++ {
		frame, err := framer.ReadFrame()
		if err != nil {
			return err
		}
		switch f := frame.(type) {
		case *http2.SettingsFrame:
			if !f.IsAck() {
				if err = framer.WriteSettingsAck(); err != nil {
					return err
				}
			}
		case *http2.PingFrame:
			if !f.Flags.Has(http2.FlagPingAck) {
				if err = framer.WritePing(true, f.Data); err != nil {
					return err
				}
			}
		case *http2.MetaHeadersFrame:
			if f.StreamID != 1 || f.Truncated {
				return fmt.Errorf("invalid or oversized h2c response headers")
			}
			if response == nil {
				status := 0
				header := make(http.Header)
				for _, field := range f.Fields {
					if field.Name == ":status" {
						status, _ = strconv.Atoi(field.Value)
					} else if !strings.HasPrefix(field.Name, ":") {
						header.Add(field.Name, field.Value)
					}
				}
				if status >= 100 && status < 200 {
					continue
				}
				if status < 200 || status > 599 {
					return fmt.Errorf("h2c upstream returned invalid final status")
				}
				response = &http.Response{StatusCode: status, Status: strconv.Itoa(status) + " " + http.StatusText(status), ProtoMajor: 1, ProtoMinor: 1, Header: header, Close: true, Request: req}
			}
			ended = f.StreamEnded()
		case *http2.DataFrame:
			if f.StreamID != 1 || response == nil {
				return fmt.Errorf("h2c data before response headers")
			}
			if body.Len()+len(f.Data()) > 64<<20 {
				return fmt.Errorf("h2c response exceeds 64 MiB")
			}
			body.Write(f.Data())
			ended = f.StreamEnded()
			if !ended {
				if n := f.Header().Length; n > 0 {
					if err = framer.WriteWindowUpdate(0, n); err != nil {
						return err
					}
					if err = framer.WriteWindowUpdate(1, n); err != nil {
						return err
					}
				}
			}
		case *http2.RSTStreamFrame:
			return fmt.Errorf("h2c upstream reset stream: %s", f.ErrCode)
		case *http2.GoAwayFrame:
			if f.ErrCode != http2.ErrCodeNo || f.LastStreamID < 1 {
				return fmt.Errorf("h2c upstream closed connection: %s", f.ErrCode)
			}
		}
		if ended {
			if response == nil {
				return fmt.Errorf("h2c response has no final headers")
			}
			response.Body = io.NopCloser(bytes.NewReader(body.Bytes()))
			if req.Method == "HEAD" {
				response.Body = http.NoBody
				response.ContentLength = -1
				if value := response.Header.Get("Content-Length"); value != "" {
					n, err := strconv.ParseInt(value, 10, 64)
					if err != nil || n < 0 {
						return fmt.Errorf("h2c upstream returned invalid HEAD content length")
					}
					response.ContentLength = n
				}
			} else {
				response.ContentLength = int64(body.Len())
				response.Header.Del("Content-Length")
			}
			return response.Write(dst)
		}
	}
	return fmt.Errorf("h2c response exceeded frame limit")
}
