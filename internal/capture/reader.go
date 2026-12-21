package capture

import (
	"bufio"
	"bytes"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"io"
)

type Reader struct {
	pcap *pcapgo.Reader
	ng   *pcapgo.NgReader
}

func NewReader(r io.Reader) (*Reader, error) {
	b := bufio.NewReaderSize(r, 256*1024)
	h, e := b.Peek(4)
	if e != nil {
		return nil, e
	}
	out := &Reader{}
	if bytes.Equal(h, []byte{0x0a, 0x0d, 0x0d, 0x0a}) {
		out.ng, e = pcapgo.NewNgReader(&validatedNGReader{in: b}, pcapgo.NgReaderOptions{WantMixedLinkType: true})
	} else {
		out.pcap, e = pcapgo.NewReader(b)
	}
	if out.pcap != nil {
		out.pcap.SetSnaplen(1024 * 1024)
	}
	return out, e
}
func (r *Reader) Read() ([]byte, gopacket.CaptureInfo, layers.LinkType, error) {
	if r.pcap != nil {
		b, c, e := r.pcap.ReadPacketData()
		// EOF after a complete record header with promised packet bytes is a
		// truncated record, not a clean end of the capture.
		if e == io.EOF && c.CaptureLength > 0 {
			e = io.ErrUnexpectedEOF
		}
		return b, c, r.pcap.LinkType(), e
	}
	b, c, e := r.ng.ReadPacketData()
	link := r.ng.LinkType()
	if len(c.AncillaryData) > 0 {
		if l, ok := c.AncillaryData[0].(layers.LinkType); ok {
			link = l
		}
	}
	return b, c, link, e
}
