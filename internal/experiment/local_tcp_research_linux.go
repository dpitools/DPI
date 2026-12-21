//go:build linux

package experiment

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The TCP research adapters below deliberately use an application-owned
// loopback endpoint. They exercise the Linux TCP API and record what the
// endpoint accepted; they do not inject packets into an ordinary host flow or
// claim anything about a censor on the Internet.
const (
	tcpResearchRequest  = "MEDODPI-LIVE-TCP-RESEARCH-REQUEST"
	tcpResearchResponse = "MEDODPI-LIVE-TCP-RESEARCH-RESPONSE"
	tcpResearchOOB      = "MEDODPI-LIVE-TCP-OOB"
)

type tcpResearchServerResult struct {
	received []byte
	response []byte
	accepted bool
	err      error
	mss      int
}

func runLinuxTCPResearchLocal(ctx context.Context, c Config) (*EndpointObservation, *EndpointObservation, error) {
	baseline, err := runLinuxTCPResearchTrial(ctx, c, false)
	if err != nil {
		return nil, nil, err
	}
	if c.Lifecycle != nil {
		if err := c.Lifecycle.BeforeCandidate(ctx, baseline); err != nil {
			return baseline, nil, err
		}
	}
	candidate, err := runLinuxTCPResearchTrial(ctx, c, true)
	if err != nil {
		// A method-specific transport limitation is evidence, not a manager
		// failure. Return the candidate observation so it is persisted and shown.
		if candidate == nil {
			return baseline, nil, err
		}
		candidate.Error = err.Error()
		candidate.Outcome = "LIVE_METHOD_INCONCLUSIVE"
	}
	return baseline, candidate, nil
}

func runLinuxTCPResearchTrial(ctx context.Context, c Config, candidate bool) (*EndpointObservation, error) {
	clientMSS, serverMSS := 0, 0
	if candidate && c.Method == 57 {
		cfg := tcpResearchConfig(c)
		if cfg.ClientMSS != nil {
			clientMSS = int(*cfg.ClientMSS)
		}
		if cfg.ServerMSS != nil {
			serverMSS = int(*cfg.ServerMSS)
		}
		if clientMSS == 0 {
			clientMSS = 1200
		}
		if serverMSS == 0 {
			serverMSS = 1200
		}
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		return nil, fmt.Errorf("listen for live TCP method %d: %w", c.Method, err)
	}
	defer listener.Close()
	if c.Method == 56 && candidate && c.Variant == 3 {
		if err := setTCPOption(listener, unix.IPPROTO_TCP, unix.TCP_FASTOPEN, 16); err != nil {
			return nil, fmt.Errorf("enable TCP Fast Open listener: %w", err)
		}
	}
	if serverMSS > 0 {
		if err := setTCPOption(listener, unix.IPPROTO_TCP, unix.TCP_MAXSEG, serverMSS); err != nil {
			return nil, fmt.Errorf("set live server MSS: %w", err)
		}
	}
	address := listener.Addr().String()
	if c.Lifecycle != nil {
		if err := c.Lifecycle.Begin(ctx, address, "tcp", candidate); err != nil {
			return nil, err
		}
	}
	serverDone := make(chan tcpResearchServerResult, 1)
	go serveTCPResearchEndpoint(ctx, listener, []byte(tcpResearchRequest), serverDone)

	started := time.Now()
	var conn net.Conn
	wireBytes := len(tcpResearchRequest)
	methodEvidence := map[string]any{
		"Method":                  c.Method,
		"Candidate":               candidate,
		"Adapter":                 "Linux loopback TCP endpoint",
		"CensorshipEffectiveness": "NOT_MEASURED",
	}
	if c.Method == 56 && candidate && c.Variant == 3 {
		conn, err = dialTCPFastOpen(ctx, address, []byte(tcpResearchRequest))
		methodEvidence["Transport"] = "MSG_FASTOPEN"
		methodEvidence["SYNDataRequested"] = true
	} else {
		dialer := net.Dialer{}
		if clientMSS > 0 {
			dialer.Control = func(_, _ string, raw syscall.RawConn) error {
				return setRawTCPOption(raw, unix.IPPROTO_TCP, unix.TCP_MAXSEG, clientMSS)
			}
		}
		conn, err = dialer.DialContext(ctx, "tcp4", address)
		if c.Method == 57 && candidate {
			methodEvidence["Transport"] = "TCP_MAXSEG"
			methodEvidence["ClientMSSRequested"] = clientMSS
		}
	}
	if err != nil {
		result := tcpResearchEndpointObservation(c, address, []byte(tcpResearchRequest), nil, started, methodEvidence)
		result.Outcome = "LIVE_METHOD_UNSUPPORTED"
		return result, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if !(c.Method == 56 && candidate && c.Variant == 3) {
		if _, err = conn.Write([]byte(tcpResearchRequest)); err != nil {
			return tcpResearchEndpointObservation(c, address, []byte(tcpResearchRequest), nil, started, methodEvidence), fmt.Errorf("write live TCP method request: %w", err)
		}
	}
	if c.Method == 55 && candidate && c.Variant == 2 {
		if err = sendTCPOutOfBand(conn, []byte(tcpResearchOOB)); err != nil {
			methodEvidence["OOBSendSucceeded"] = false
			return tcpResearchEndpointObservation(c, address, []byte(tcpResearchRequest), nil, started, methodEvidence), fmt.Errorf("send TCP urgent/OOB data: %w", err)
		}
		wireBytes += len(tcpResearchOOB)
		methodEvidence["Transport"] = "MSG_OOB"
		methodEvidence["OOBSendSucceeded"] = true
		methodEvidence["OOBPayloadSHA256"] = hashBytes([]byte(tcpResearchOOB))
	}
	response, readErr := io.ReadAll(io.LimitReader(conn, 64*1024))
	if readErr != nil {
		return tcpResearchEndpointObservation(c, address, []byte(tcpResearchRequest), nil, started, methodEvidence), fmt.Errorf("read live TCP method response: %w", readErr)
	}
	server := <-serverDone
	methodEvidence["ServerReceivedExactRequest"] = server.accepted
	methodEvidence["ServerReceivedBytes"] = len(server.received)
	if server.err != nil {
		methodEvidence["ServerError"] = server.err.Error()
	}
	if server.mss > 0 {
		methodEvidence["ServerEffectiveMSS"] = server.mss
	}
	if c.Method == 57 && clientMSS > 0 {
		if value, getErr := getTCPOption(conn, unix.IPPROTO_TCP, unix.TCP_MAXSEG); getErr == nil {
			methodEvidence["ClientEffectiveMSS"] = value
		}
		methodEvidence["ServerMSSRequested"] = serverMSS
	}
	result := tcpResearchEndpointObservation(c, address, []byte(tcpResearchRequest), response, started, methodEvidence)
	result.WireBytes = wireBytes
	result.HandshakeComplete = true
	if !server.accepted {
		result.ApplicationSucceeded = false
		result.ProtocolAccepted = false
		result.Outcome = "LIVE_METHOD_ENDPOINT_REJECTED"
		if server.err != nil {
			result.Error = server.err.Error()
		}
		return result, nil
	}
	if string(response) == tcpResearchResponse {
		result.ApplicationSucceeded = true
		result.ProtocolAccepted = true
		if candidate {
			result.Outcome = "LIVE_METHOD_APPLICATION_SUCCEEDED"
		}
	}
	return result, nil
}

func serveTCPResearchEndpoint(ctx context.Context, listener *net.TCPListener, expected []byte, done chan<- tcpResearchServerResult) {
	result := tcpResearchServerResult{}
	conn, err := listener.AcceptTCP()
	if err != nil {
		result.err = err
		done <- result
		return
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	result.received = make([]byte, len(expected))
	if _, err = io.ReadFull(conn, result.received); err != nil {
		result.err = err
		done <- result
		return
	}
	result.accepted = string(result.received) == string(expected)
	result.mss, _ = getTCPOption(conn, unix.IPPROTO_TCP, unix.TCP_MAXSEG)
	if result.accepted {
		_, result.err = conn.Write([]byte(tcpResearchResponse))
		result.response = []byte(tcpResearchResponse)
	}
	done <- result
}

func tcpResearchEndpointObservation(c Config, address string, input, response []byte, started time.Time, evidence map[string]any) *EndpointObservation {
	out := &EndpointObservation{
		Implementation:         "MedoDPI Linux live TCP method adapter",
		Version:                runtime.Version(),
		Address:                address,
		Outcome:                "LIVE_METHOD_ENDPOINT_REJECTED",
		RequestSHA256:          hashBytes(input),
		ResponseSHA256:         hashBytes(response),
		ExpectedResponseSHA256: hashBytes([]byte(tcpResearchResponse)),
		InputBytes:             len(input),
		WireBytes:              len(input),
		WriteChunks:            1,
		DurationMS:             float64(time.Since(started).Microseconds()) / 1000,
		MethodEvidence:         evidence,
	}
	out.ApplicationSucceeded = string(response) == tcpResearchResponse
	out.ProtocolAccepted = out.ApplicationSucceeded
	if out.ApplicationSucceeded {
		out.Outcome = "APPLICATION_REQUEST_SUCCEEDED"
	}
	return out
}

func dialTCPFastOpen(ctx context.Context, address string, payload []byte) (net.Conn, error) {
	parsed, err := net.ResolveTCPAddr("tcp4", address)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	sa := &unix.SockaddrInet4{Port: parsed.Port}
	copy(sa.Addr[:], parsed.IP.To4())
	if _, err = unix.SendmsgN(fd, payload, nil, sa, unix.MSG_FASTOPEN); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "medodpi-tfo")
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("cannot wrap Fast Open socket")
	}
	conn, err := net.FileConn(file)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func sendTCPOutOfBand(conn net.Conn, payload []byte) error {
	sys, ok := conn.(syscall.Conn)
	if !ok {
		return fmt.Errorf("connection does not expose a Linux socket")
	}
	raw, err := sys.SyscallConn()
	if err != nil {
		return err
	}
	var sendErr error
	controlErr := raw.Control(func(fd uintptr) {
		sendErr = unix.Send(int(fd), payload, unix.MSG_OOB)
	})
	if controlErr != nil {
		return controlErr
	}
	return sendErr
}

func setTCPOption(listener *net.TCPListener, level, option, value int) error {
	raw, err := listener.SyscallConn()
	if err != nil {
		return err
	}
	return setRawTCPOption(raw, level, option, value)
}

func setRawTCPOption(raw syscall.RawConn, level, option, value int) error {
	var controlErr error
	err := raw.Control(func(fd uintptr) { controlErr = unix.SetsockoptInt(int(fd), level, option, value) })
	if err != nil {
		return err
	}
	return controlErr
}

func getTCPOption(conn net.Conn, level, option int) (int, error) {
	sys, ok := conn.(syscall.Conn)
	if !ok {
		return 0, fmt.Errorf("connection does not expose a Linux socket")
	}
	raw, err := sys.SyscallConn()
	if err != nil {
		return 0, err
	}
	var value int
	var controlErr error
	err = raw.Control(func(fd uintptr) { value, controlErr = unix.GetsockoptInt(int(fd), level, option) })
	if err != nil {
		return 0, err
	}
	return value, controlErr
}
