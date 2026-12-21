//go:build linux

package method01

import (
	"context"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"medodpi/internal/capture"
	"medodpi/internal/flow"
)

func RunLive(ctx context.Context, id string, settings Settings, request LiveRequest, m *capture.Manager) (*LiveReport, error) {
	target, err := settings.Resolve(request)
	if err != nil {
		return nil, err
	}
	iface, err := net.InterfaceByName(request.Interface)
	if err != nil {
		return nil, err
	}
	report := &LiveReport{ID: id, Execution: "LIVE", Status: "INCONCLUSIVE", Profile: request.Profile, Interface: request.Interface, Mode: request.Mode, Target: net.JoinHostPort(target.IP, fmt.Sprint(target.Port)), Started: time.Now().UTC(), PayloadSHA256: Hash([]byte(request.Payload)), PayloadBytes: len(request.Payload), ServerObserved: "UNVERIFIED", TCPAccepted: "UNVERIFIED", ApplicationDelivered: "UNVERIFIED", DPIConclusion: "UNVERIFIED", Events: []string{}, Assumptions: "Dedicated fresh IPv4 TCP connection. Probe ends at server ACK minus one, derived from payload length; no arbitrary sequence offset. State is inferred from captured handshake. DIRECT/VPN is operator-selected; sockets are bound to this interface. VPN inner TCP is not the encrypted outer transport. Server capture/application evidence is not available from the client alone."}
	defer func() {
		report.Ended = time.Now().UTC()
		report.DurationMS = float64(time.Since(report.Started).Microseconds()) / 1000
	}()
	recordError := func(e error) {
		if e != nil {
			report.Error = e.Error()
			report.Events = append(report.Events, e.Error())
		}
	}
	var observers []*directionCapture
	fd := -1
	if request.Profile != "A" {
		fd, err = unix.Socket(unix.AF_INET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
		if err != nil {
			recordError(fmt.Errorf("raw socket permission: %w", err))
			return report, nil
		}
		defer unix.Close(fd)
		if err = unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, request.Interface); err != nil {
			recordError(err)
			return report, nil
		}
		if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
			recordError(err)
			return report, nil
		}
	}
	if err = m.SetContext("method01", id, ""); err != nil {
		recordError(err)
		return report, nil
	}
	if err = m.Start(capture.Config{Interface: request.Interface, Filter: fmt.Sprintf("tcp and host %s and port %d", target.IP, target.Port), Snaplen: 65535, BufferMB: 16, Duration: 15, PacketLimit: 12000}); err != nil {
		recordError(err)
		return report, nil
	}
	defer func() {
		// Drain the libpcap ring even when a connection was reset or canceled.
		timer := time.NewTimer(1200 * time.Millisecond)
		<-timer.C
		m.Stop()
		stats := m.Status()
		report.ClientCaptureID = stats.FileID
		report.ClientPacketCount = stats.Packets
		if stats.Error != "" || stats.StorageFailures > 0 || stats.PipelineDrops > 0 || stats.DisplayEvicted > 0 || stats.FlowEvictions > 0 {
			report.CaptureError = "capture incomplete: " + stats.Error
		}
		if stats.Packets == 0 {
			report.CaptureError = "no packets observed on selected interface"
		}
		for _, f := range m.Flows() {
			if f.Client != bracket(report.Client) || f.Server != bracket(report.Target) {
				continue
			}
			report.Resets += f.Resets
			for _, d := range f.Directions {
				report.Retransmissions += d.Retransmissions
			}
		}
		for offset := 0; offset < stats.Retained; offset += 2000 {
			packets, _, e := m.Packets("", 0, offset, 2000)
			if e != nil {
				report.CaptureError = e.Error()
				break
			}
			for _, p := range packets {
				if net.JoinHostPort(p.Source, fmt.Sprint(p.SrcPort)) != report.Client || net.JoinHostPort(p.Destination, fmt.Sprint(p.DstPort)) != report.Target || Hash(p.Payload) != report.PayloadSHA256 {
					continue
				}
				if p.Seq == report.ExperimentalSequence && report.ProbeTransmitted {
					report.ProbeCaptured = true
				}
				if p.Seq == report.OriginalSequence && report.LegitimateTransmitted {
					report.LegitimateCaptured = true
				}
			}
		}
		finishDirections(observers, report)
		report.Status = LiveOutcome(report)
	}()
	ready, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = m.WaitReady(ready)
	cancel()
	if err != nil {
		recordError(err)
		return report, nil
	}
	report.Events = append(report.Events, "Client capture ready before TCP connection")
	observers, err = startDirections(ctx, id, target, request, m)
	if err != nil {
		recordError(err)
		report.CaptureError = err.Error()
		return report, nil
	}
	report.Events = append(report.Events, "Independent physical/VPN incoming/outgoing capture processes ready")
	dialer := net.Dialer{Timeout: 4 * time.Second, Control: func(_, _ string, rc syscall.RawConn) error {
		var e error
		if err := rc.Control(func(fd uintptr) {
			e = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, request.Interface)
		}); err != nil {
			return err
		}
		return e
	}}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp4", report.Target)
	report.ConnectMS = float64(time.Since(start).Microseconds()) / 1000
	if err != nil {
		recordError(err)
		return report, nil
	}
	defer conn.Close()
	report.Connected = true
	report.Client = conn.LocalAddr().String()
	closeOnCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer closeOnCancel()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	state, err := Observe(ctx, m, report.Client, report.Target)
	if err != nil {
		recordError(err)
		return report, nil
	}
	report.OriginalSequence = *state.Directions[0].Next
	report.Acknowledgment = *state.Directions[1].Next
	report.AdvertisedWindow = state.Directions[1].Window
	report.WindowScale = state.Directions[1].Scale
	payload := []byte(request.Payload)
	if request.Profile != "A" {
		raw, analysis, e := BuildProbe(state, report.Client, report.Target, payload, iface.MTU)
		if e != nil {
			recordError(e)
			return report, nil
		}
		report.Construction = ConstructionEvidence{Validated: true, Bytes: len(raw), SHA256: Hash(raw)}
		report.Analysis = &analysis
		report.ExperimentalSequence = analysis.Sequence
		if ctx.Err() != nil {
			recordError(ctx.Err())
			return report, nil
		}
		ip := net.ParseIP(target.IP).To4()
		report.Transmission = TransmissionEvidence{Attempted: true, At: time.Now().UTC()}
		if e = unix.Sendto(fd, raw, 0, &unix.SockaddrInet4{Port: target.Port, Addr: [4]byte{ip[0], ip[1], ip[2], ip[3]}}); e != nil {
			report.Transmission.Error = e.Error()
			recordError(e)
			return report, nil
		}
		report.Transmission.SocketReturnedSuccess = true
		report.ProbeTransmitted = true
		report.Events = append(report.Events, "One validated out-of-window segment submitted to raw socket; capture confirmation is independent")
		// One probe per connection, with a short observation interval before C.
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			recordError(ctx.Err())
			return report, nil
		case <-timer.C:
		}
	}
	if request.Profile != "B" {
		written := 0
		for written < len(payload) {
			n, e := conn.Write(payload[written:])
			written += n
			if e != nil {
				recordError(e)
				return report, nil
			}
			if n == 0 {
				recordError(io.ErrShortWrite)
				return report, nil
			}
		}
		report.LegitimateTransmitted = true
		report.Events = append(report.Events, "Controlled legitimate payload written on dedicated connection")
	}
	// A write-side FIN lets a generic echo/recording server finish its read.
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.CloseWrite()
	}
	_ = conn.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
	response, e := io.ReadAll(io.LimitReader(conn, 4097))
	report.ResponseBytes = len(response)
	report.ResponseSHA256 = Hash(response)
	if len(response) > 4096 {
		recordError(fmt.Errorf("response exceeds 4 KiB retention limit"))
	} else if e != nil {
		recordError(fmt.Errorf("response read (does not prove filtering): %w", e))
	}
	return report, nil
}
func Observe(ctx context.Context, m *capture.Manager, client, server string) (*flow.Flow, error) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		for _, f := range m.Flows() {
			if f.Client == bracket(client) && f.Server == bracket(server) && f.Handshake && f.State == "ESTABLISHED" {
				return f.Snapshot(), nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout.C:
			return nil, fmt.Errorf("dedicated connection handshake not captured; payload not transmitted")
		case <-ticker.C:
		}
	}
}
func bracket(v string) string {
	h, p, e := net.SplitHostPort(v)
	if e != nil {
		return ""
	}
	return "[" + h + "]:" + p
}
func LiveOutcome(r *LiveReport) string {
	if !r.Connected {
		if r.Error != "" {
			return "CONNECTION_FAILED"
		}
		return "INCONCLUSIVE"
	}
	if r.CaptureError != "" || r.Resets > 0 {
		return "INCONCLUSIVE"
	}
	if r.Profile == "A" && r.LegitimateCaptured && r.Error == "" {
		return "CLIENT_OPERATION_OBSERVED"
	}
	if r.Profile == "B" && r.ProbeCaptured {
		return "CLIENT_OPERATION_OBSERVED"
	}
	if r.Profile == "C" && r.ProbeCaptured && r.LegitimateCaptured {
		return "CLIENT_OPERATION_OBSERVED"
	}
	return "INCONCLUSIVE"
}
