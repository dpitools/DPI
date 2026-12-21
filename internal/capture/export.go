package capture

import (
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"io"
	"medodpi/internal/displayfilter"
	"medodpi/internal/packet"
)

func (m *Manager) Snapshot(filter string, ids map[uint64]bool) ([]*packet.Packet, error) {
	pred, e := displayfilter.Compile(filter)
	if e != nil {
		return nil, e
	}
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	out := []*packet.Packet{}
	for element := m.ring.Front(); element != nil; element = element.Next() {
		p := element.Value.(*packet.Packet)
		if pred(p) && (len(ids) == 0 || ids[p.Number]) {
			out = append(out, p)
		}
	}
	if len(ids) > 0 && len(out) != len(ids) {
		return nil, fmt.Errorf("selection is incomplete: some packet numbers are no longer retained or do not match the filter")
	}
	return out, nil
}
func Export(out io.Writer, rows []*packet.Packet, format string) error {
	if len(rows) == 0 {
		return fmt.Errorf("no retained packets selected")
	}
	if format == "pcap" {
		link := rows[0].LinkType
		for _, p := range rows {
			if p.LinkType != link {
				return fmt.Errorf("mixed link types require PCAPNG")
			}
		}
		w := pcapgo.NewWriterNanos(out)
		if e := w.WriteFileHeader(1024*1024, layers.LinkType(link)); e != nil {
			return e
		}
		for _, p := range rows {
			ci := gopacket.CaptureInfo{Timestamp: p.Timestamp, CaptureLength: len(p.Raw), Length: p.Length}
			if e := w.WritePacket(ci, p.Raw); e != nil {
				return e
			}
		}
		return nil
	}
	if format != "pcapng" {
		return fmt.Errorf("format must be pcap or pcapng")
	}
	var writer *pcapgo.NgWriter
	interfaces := map[string]int{}
	for _, p := range rows {
		key := fmt.Sprintf("%d/%d", p.Interface, p.LinkType)
		id, ok := interfaces[key]
		if !ok {
			intf := pcapgo.DefaultNgInterface
			intf.Name = fmt.Sprintf("original-interface-%d", p.Interface)
			intf.LinkType = layers.LinkType(p.LinkType)
			intf.SnapLength = 1024 * 1024
			var e error
			if writer == nil {
				writer, e = pcapgo.NewNgWriterInterface(out, intf, pcapgo.DefaultNgWriterOptions)
				id = 0
			} else {
				id, e = writer.AddInterface(intf)
			}
			if e != nil {
				return e
			}
			interfaces[key] = id
		}
		ci := gopacket.CaptureInfo{Timestamp: p.Timestamp, CaptureLength: len(p.Raw), Length: p.Length, InterfaceIndex: id}
		if e := writer.WritePacket(ci, p.Raw); e != nil {
			return e
		}
	}
	return writer.Flush()
}
