package method01

import (
	"context"
	"fmt"
	"io"
	"strings"

	"medodpi/internal/capture"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

type Analyzer struct {
	Tracker *flow.Tracker
	windows map[string][2]*Window
}

func NewAnalyzer() *Analyzer { return &Analyzer{Tracker: flow.New(), windows: map[string][2]*Window{}} }
func (a *Analyzer) Add(p *packet.Packet) Row {
	// The shared tracker assigns generation-specific IDs and negotiates options.
	a.Tracker.Add(p)
	row := Row{Packet: p.Number, Timestamp: p.Timestamp, FlowID: p.FlowID, Source: fmt.Sprintf("%s:%d", p.Source, p.SrcPort), Destination: fmt.Sprintf("%s:%d", p.Destination, p.DstPort), Flags: p.Flags, Checksum: p.Checksum, Sequence: p.Seq, Acknowledgment: p.Ack, AdvertisedWindow: p.Window, Annotations: p.Analysis}
	f := a.Tracker.Flows[p.FlowID]
	if f == nil {
		row.Analysis = Classify(Segment{}, nil)
		return row
	}
	dir := 0
	if fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort) != f.Client {
		dir = 1
	}
	windows := a.windows[f.ID]
	row.Analysis = Classify(Segment{Sequence: p.Seq, PayloadLength: uint32(p.PayloadLength), SYN: strings.Contains(p.Flags, "S"), FIN: strings.Contains(p.Flags, "F")}, windows[1-dir])
	if p.Truncated || p.Fragmented || p.DecodeError || strings.HasPrefix(p.Checksum, "invalid") {
		row.Analysis.Classification = "AMBIGUOUS"
		row.Analysis.Acceptable = nil
		row.Analysis.Explanation = "Truncation, fragmentation, decoding or checksum evidence prevents a reliable TCP acceptability conclusion; local checksum offload may explain checksum artifacts."
	}
	if !p.Truncated && !p.Fragmented && !p.DecodeError && strings.Contains(p.Flags, "A") && f.SYNACKSeen && f.Directions[0].Initial != nil && f.Directions[1].Initial != nil {
		scale := f.Directions[dir].Scale
		size := uint32(p.Window)
		if !strings.Contains(p.Flags, "S") && f.WindowNegotiated {
			size <<= *scale
		}
		windows[dir] = &Window{Next: p.Ack, Size: size, Scale: scale, Evidence: "INFERRED from captured peer ACK and advertised window; SYN windows are unscaled"}
		a.windows[f.ID] = windows
	}
	// The tracker is bounded; remove associated per-generation estimates too.
	if len(a.windows) > a.Tracker.Limit {
		for id := range a.windows {
			if a.Tracker.Flows[id] == nil {
				delete(a.windows, id)
			}
		}
	}
	return row
}
func Analyze(ctx context.Context, input io.Reader, limit int) (CaptureReport, error) {
	report := CaptureReport{Classes: map[string]uint64{}, Rows: []Row{}, Warnings: []string{"Local GRO/GSO/TSO and checksum offload can change packet shape and checksum observations.", "Receive-window state is reconstructed; it is not an endpoint's internal state."}}
	reader, err := capture.NewReader(input)
	if err != nil {
		return report, err
	}
	analyzer := NewAnalyzer()
	for {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		raw, ci, link, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return report, fmt.Errorf("packet %d: %w", report.Packets+1, err)
		}
		report.Packets++
		p := packet.Decode(raw, ci, link, report.Packets)
		if p.HeaderLength == 0 {
			continue
		}
		report.TCPPackets++
		row := analyzer.Add(p)
		report.Classes[row.Analysis.Classification]++
		if strings.Contains(p.Flags, "R") {
			report.Resets++
		}
		for _, note := range p.Analysis {
			if strings.Contains(note, "retransmission / overlap") {
				report.Retransmissions++
			}
			if strings.Contains(note, "out-of-order") {
				report.OutOfOrder++
			}
		}
		if len(report.Rows) < limit {
			report.Rows = append(report.Rows, row)
		} else {
			report.RowsTruncated = true
		}
	}
	report.FlowEvictions = analyzer.Tracker.Evictions
	return report, nil
}
