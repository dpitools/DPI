//go:build linux

package method01

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"medodpi/internal/capture"
	"medodpi/internal/platform"
)

type directionCapture struct {
	manager  *capture.Manager
	evidence CaptureEvidence
}

func startDirections(ctx context.Context, id string, target Target, request LiveRequest, main *capture.Manager) ([]*directionCapture, error) {
	type point struct{ iface, location, filter string }
	innerFilter := fmt.Sprintf("tcp and host %s and port %d", target.IP, target.Port)
	points := []point{{request.Interface, "PHYSICAL", innerFilter}}
	if request.Mode == "VPN" {
		points = []point{{request.Interface, "VPN_INNER", innerFilter}, {target.PhysicalInterface, "PHYSICAL_VPN_OUTER", fmt.Sprintf("%s and host %s and port %d", target.VPNTransport, target.VPNPeerIP, target.VPNPeerPort)}}
	}
	var out []*directionCapture
	for _, p := range points {
		offload := readOffloads(ctx, p.iface)
		for _, direction := range []string{"out", "in"} {
			m := capture.New(main.Root)
			m.OnFile = main.OnFile
			d := &directionCapture{manager: m, evidence: CaptureEvidence{Interface: p.iface, Direction: direction, Location: p.location, Filter: p.filter, Backend: "tcpdump/libpcap -Q " + direction, OffloadSnapshot: offload, Limitations: "OBSERVED at local interface capture hook, not independently on the wire. TSO/GSO may precede segmentation; GRO may merge incoming segments; TX checksum offload can leave incomplete checksums. Outer VPN packets cannot be matched to inner TCP SEQ/ACK. Capture drop count is unknown unless explicitly populated."}}
			out = append(out, d)
			if err := m.SetContext("method01-"+p.location+"-"+direction, id, ""); err != nil {
				return out, err
			}
			if err := m.Start(capture.Config{Interface: p.iface, Direction: direction, Filter: p.filter, Snaplen: 65535, BufferMB: 8, Duration: 15, PacketLimit: 12000}); err != nil {
				return out, err
			}
			ready, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := m.WaitReady(ready)
			cancel()
			if err != nil {
				return out, fmt.Errorf("%s %s capture not ready: %w", p.iface, direction, err)
			}
		}
	}
	return out, nil
}
func readOffloads(ctx context.Context, iface string) string {
	path := platform.Find("ethtool")
	if path == "" {
		return "UNVERIFIED: ethtool is not installed; no offload settings changed"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	cmd := platform.Command(ctx, path, "-k", iface)
	var output platform.LimitedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if e := cmd.Run(); e != nil {
		return "UNVERIFIED: ethtool snapshot failed: " + e.Error()
	}
	return output.String()
}
func finishDirections(observers []*directionCapture, report *LiveReport) {
	// All direction-specific processes stop before reading their final archives.
	for _, d := range observers {
		d.manager.Stop()
	}
	report.ProbeCaptured = false
	report.LegitimateCaptured = false
	for _, d := range observers {
		stats := d.manager.Status()
		d.evidence.FileID = stats.FileID
		d.evidence.Packets = stats.Packets
		d.evidence.Started = stats.Started
		d.evidence.Ended = time.Now().UTC()
		d.evidence.BackendDrops = stats.BackendDrops
		d.evidence.Error = stats.Error
		if stats.FileID == "" || stats.StorageFailures > 0 || stats.PipelineDrops > 0 || stats.DisplayEvicted > 0 || stats.FlowEvictions > 0 {
			d.evidence.Error = "capture unavailable or retention/processing incomplete: " + stats.Error
		}
		if file, ok := d.manager.File(stats.FileID); ok {
			hash, e := hashFile(file.Path)
			if e != nil {
				d.evidence.Error = e.Error()
			} else {
				d.evidence.SHA256 = hash
			}
		}
		if d.evidence.Interface == report.Interface {
			for offset := 0; offset < stats.Retained; offset += 2000 {
				packets, _, e := d.manager.Packets("", 0, offset, 2000)
				if e != nil {
					d.evidence.Error = e.Error()
					break
				}
				for _, p := range packets {
					source := net.JoinHostPort(p.Source, fmt.Sprint(p.SrcPort))
					dest := net.JoinHostPort(p.Destination, fmt.Sprint(p.DstPort))
					if d.evidence.Direction == "out" && source == report.Client && dest == report.Target && Hash(p.Payload) == report.PayloadSHA256 {
						if report.ProbeTransmitted && p.Seq == report.ExperimentalSequence {
							report.ProbeCaptured = true
						}
						if report.LegitimateTransmitted && p.Seq == report.OriginalSequence {
							report.LegitimateCaptured = true
						}
					}
					if d.evidence.Direction == "in" && source == report.Target && dest == report.Client {
						report.IncomingResponsePackets++
						if p.Flags != "" {
							for _, flag := range p.Flags {
								if flag == 'A' {
									report.IncomingACKPackets++
									break
								}
							}
						}
						if p.PayloadLength > 0 {
							report.IncomingDataPackets++
						}
					}
				}
			}
		}
		if d.evidence.Error != "" {
			report.CaptureError = d.evidence.Error
		}
		report.Captures = append(report.Captures, d.evidence)
		d.manager.Close()
	}
}
func hashFile(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
