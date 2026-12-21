//go:build linux

package laboratory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/afpacket"
	"github.com/google/gopacket/layers"
	"golang.org/x/sys/unix"
	"medodpi/internal/experiment"
)

const (
	method1LabClient = "10.10.1.2"
	method1LabServer = "10.10.2.2"
	method1LabPort   = 8080
)

type liveTCPObservation struct {
	sourceIP, destinationIP     string
	sourcePort, destinationPort uint16
	sequence, acknowledgment    uint32
	window                      uint16
	windowScale                 uint8
	syn, ack                    bool
	timestamp                   time.Time
}

// RunLiveMethod1 sends one Method 1 out-of-window segment only inside the
// owned client/DPI/server namespace lab, then verifies normal application bytes
// at the controlled echo endpoint. It does not measure censorship bypass.
func RunLiveMethod1(token string) (LiveMethodResult, error) {
	result := LiveMethodResult{Method: 1, Execution: "LIVE_CONTROLLED_LAB", Outcome: "INCONCLUSIVE", Target: method1LabServer, Interface: "c0", CensorshipOrBypassEffectiveness: "NOT_MEASURED"}
	if err := VerifyAgentRole("client"); err != nil {
		return result, err
	}
	owner, err := readOwnedLab(labState)
	if err != nil {
		return result, err
	}
	if token == "" || token != owner.Token {
		return result, fmt.Errorf("lab token does not match the owned lab")
	}

	capture, err := afpacket.NewTPacket(
		afpacket.OptInterface("c0"),
		afpacket.OptFrameSize(2048),
		afpacket.OptBlockSize(8192),
		afpacket.OptNumBlocks(1),
		afpacket.OptPollTimeout(20*time.Millisecond),
	)
	if err != nil {
		return result, fmt.Errorf("capture lab client handshake: %w", err)
	}
	defer capture.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observations := make(chan liveTCPObservation, 128)
	captureErrors := make(chan error, 1)
	go readLabTCP(ctx, capture, observations, captureErrors)

	connection, err := net.DialTimeout("tcp4", net.JoinHostPort(method1LabServer, fmt.Sprint(method1LabPort)), 4*time.Second)
	if err != nil {
		return result, fmt.Errorf("connect to controlled lab server: %w", err)
	}
	defer connection.Close()
	if err = connection.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return result, fmt.Errorf("set controlled connection deadline: %w", err)
	}
	local, ok := connection.LocalAddr().(*net.TCPAddr)
	if !ok || local.Port < 1 || local.Port > 65535 {
		return result, fmt.Errorf("lab TCP connection has no valid local port")
	}
	clientISN, serverISN, receiveWindow, scale, err := awaitLabHandshake(observations, captureErrors, uint16(local.Port), 3*time.Second)
	if err != nil {
		return result, err
	}
	result.ReceiverNextSequence = serverISN + 1
	result.ReceiverWindowBytes = uint32(receiveWindow) << scale
	probePayload := []byte("MEDODPI-METHOD-1-DECOY")
	packet, probeSequence, err := buildMethod1Probe(uint16(local.Port), clientISN+1, serverISN+1, receiveWindow, scale, probePayload)
	if err != nil {
		return result, err
	}
	result.ProbeSequence = probeSequence
	result.ProbePayloadSHA256 = hashLabBytes(probePayload)
	injectedAt, err := sendMethod1Probe(packet)
	if err != nil {
		return result, err
	}
	result.PeerAcknowledgmentObserved = awaitProbeAcknowledgment(observations, captureErrors, uint16(local.Port), clientISN+1, serverISN+1, injectedAt, time.Second)

	body := []byte("MEDODPI_METHOD-1-APPLICATION-CONTROL")
	request := "POST /echo HTTP/1.1\r\nHost: " + method1LabServer + "\r\nX-Medo-Lab-Token: " + token + "\r\nContent-Type: application/octet-stream\r\nContent-Length: " + fmt.Sprint(len(body)) + "\r\nConnection: close\r\n\r\n"
	applicationRequest := append([]byte(request), body...)
	for len(applicationRequest) > 0 {
		var written int
		written, err = connection.Write(applicationRequest)
		if err != nil {
			break
		}
		if written == 0 {
			err = io.ErrShortWrite
			break
		}
		applicationRequest = applicationRequest[written:]
	}
	if err != nil {
		return result, fmt.Errorf("send baseline application request: %w", err)
	}
	response, err := http.ReadResponse(bufio.NewReader(connection), &http.Request{Method: http.MethodPost})
	if err != nil {
		return result, fmt.Errorf("read controlled endpoint response: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil {
		return result, fmt.Errorf("read controlled endpoint application bytes: %w", err)
	}
	result.ApplicationStatus = response.StatusCode
	result.ApplicationBytesSHA256 = hashLabBytes(responseBody)
	result.ApplicationResponseMatched = response.StatusCode == http.StatusOK && string(responseBody) == string(body)
	if result.PeerAcknowledgmentObserved && result.ApplicationResponseMatched {
		result.Outcome = "LIVE_LAB_PACKET_AND_APPLICATION_VERIFIED"
	}
	result.Evidence = "One out-of-window TCP segment was sent on the owned lab path. The server ACK and exact application response are recorded independently. This lab has no censorship appliance and establishes no real-network bypass effectiveness."
	if !result.ApplicationResponseMatched {
		return result, fmt.Errorf("controlled endpoint did not return the exact application bytes (status %d)", result.ApplicationStatus)
	}
	return result, nil
}

func readLabTCP(ctx context.Context, capture *afpacket.TPacket, out chan<- liveTCPObservation, failures chan<- error) {
	for {
		packetData, info, err := capture.ReadPacketData()
		if err != nil {
			if errors.Is(err, afpacket.ErrTimeout) {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			select {
			case failures <- err:
			default:
			}
			return
		}
		observation, ok := decodeLabTCP(packetData, info.Timestamp)
		if !ok {
			continue
		}
		select {
		case out <- observation:
		case <-ctx.Done():
			return
		}
	}
}

func decodeLabTCP(data []byte, timestamp time.Time) (liveTCPObservation, bool) {
	packet := gopacket.NewPacket(data, layers.LayerTypeEthernet, gopacket.DecodeOptions{Lazy: true, NoCopy: false})
	ip, ok := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	if !ok || ip.SrcIP.String() != method1LabClient && ip.SrcIP.String() != method1LabServer || ip.DstIP.String() != method1LabClient && ip.DstIP.String() != method1LabServer {
		return liveTCPObservation{}, false
	}
	tcp, ok := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok {
		return liveTCPObservation{}, false
	}
	observation := liveTCPObservation{
		sourceIP: ip.SrcIP.String(), destinationIP: ip.DstIP.String(),
		sourcePort: uint16(tcp.SrcPort), destinationPort: uint16(tcp.DstPort),
		sequence: tcp.Seq, acknowledgment: tcp.Ack, window: tcp.Window,
		syn: tcp.SYN, ack: tcp.ACK, timestamp: timestamp,
	}
	for _, option := range tcp.Options {
		if option.OptionType == layers.TCPOptionKindWindowScale && len(option.OptionData) == 1 && option.OptionData[0] <= 14 {
			observation.windowScale = option.OptionData[0]
		}
	}
	return observation, true
}

func awaitLabHandshake(observations <-chan liveTCPObservation, failures <-chan error, clientPort uint16, timeout time.Duration) (uint32, uint32, uint16, uint8, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var clientISN, serverISN uint32
	var serverWindow uint16
	var serverScale uint8
	var clientSeen, serverSeen bool
	for !clientSeen || !serverSeen {
		select {
		case observation := <-observations:
			if observation.sourceIP == method1LabClient && observation.destinationIP == method1LabServer && observation.sourcePort == clientPort && observation.destinationPort == method1LabPort && observation.syn && !observation.ack {
				clientISN, clientSeen = observation.sequence, true
			}
			if observation.sourceIP == method1LabServer && observation.destinationIP == method1LabClient && observation.sourcePort == method1LabPort && observation.destinationPort == clientPort && observation.syn && observation.ack {
				serverISN, serverWindow, serverScale, serverSeen = observation.sequence, observation.window, observation.windowScale, true
			}
		case err := <-failures:
			return 0, 0, 0, 0, fmt.Errorf("read lab handshake capture: %w", err)
		case <-timer.C:
			return 0, 0, 0, 0, fmt.Errorf("timed out observing the controlled TCP handshake")
		}
	}
	if serverWindow == 0 {
		return 0, 0, 0, 0, fmt.Errorf("controlled server advertised a zero receive window")
	}
	return clientISN, serverISN, serverWindow, serverScale, nil
}

func buildMethod1Probe(clientPort uint16, clientNext, serverNext uint32, serverWindow uint16, serverScale uint8, payload []byte) ([]byte, uint32, error) {
	if clientPort == 0 || serverWindow == 0 || serverScale > 14 || len(payload) == 0 || len(payload) > 512 {
		return nil, 0, fmt.Errorf("invalid controlled Method 1 probe parameters")
	}
	fixtures, err := experiment.Build(experiment.Config{Method: 1, Seq: clientNext, Ack: serverNext, Window: serverWindow, Scale: serverScale, Payload: string(payload)})
	if err != nil {
		return nil, 0, fmt.Errorf("build Method 1 probe: %w", err)
	}
	if len(fixtures) != 1 {
		return nil, 0, fmt.Errorf("Method 1 builder returned an unexpected packet count")
	}
	fixture := gopacket.NewPacket(fixtures[0].Bytes, layers.LayerTypeEthernet, gopacket.Default)
	fixtureTCP, ok := fixture.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok {
		return nil, 0, fmt.Errorf("Method 1 fixture lacks TCP")
	}
	probeSequence := fixtureTCP.Seq
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, Id: 1, SrcIP: net.ParseIP(method1LabClient).To4(), DstIP: net.ParseIP(method1LabServer).To4(), Protocol: layers.IPProtocolTCP}
	tcp := &layers.TCP{SrcPort: layers.TCPPort(clientPort), DstPort: method1LabPort, Seq: probeSequence, Ack: serverNext, Window: 65535, ACK: true, PSH: true}
	tcp.SetNetworkLayerForChecksum(ip)
	buffer := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, tcp, gopacket.Payload(payload)); err != nil {
		return nil, 0, fmt.Errorf("serialize Method 1 probe: %w", err)
	}
	return append([]byte(nil), buffer.Bytes()...), probeSequence, nil
}

func sendMethod1Probe(packet []byte) (time.Time, error) {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
	if err != nil {
		return time.Time{}, fmt.Errorf("open lab-only raw IPv4 socket: %w", err)
	}
	defer unix.Close(fd)
	if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
		return time.Time{}, fmt.Errorf("enable IPv4 header inclusion: %w", err)
	}
	destination := &unix.SockaddrInet4{Addr: [4]byte{10, 10, 2, 2}}
	sentAt := time.Now()
	if err = unix.Sendto(fd, packet, 0, destination); err != nil {
		return time.Time{}, fmt.Errorf("send fixed-address lab probe: %w", err)
	}
	return sentAt, nil
}

func awaitProbeAcknowledgment(observations <-chan liveTCPObservation, failures <-chan error, clientPort uint16, clientNext, serverNext uint32, after time.Time, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case observation := <-observations:
			if observation.timestamp.Before(after) {
				continue
			}
			if observation.sourceIP == method1LabServer && observation.destinationIP == method1LabClient && observation.sourcePort == method1LabPort && observation.destinationPort == clientPort && observation.ack && !observation.syn && observation.sequence == serverNext && observation.acknowledgment == clientNext {
				return true
			}
		case <-failures:
			return false
		case <-timer.C:
			return false
		}
	}
}

func hashLabBytes(value []byte) string {
	hash := sha256.Sum256(value)
	return hex.EncodeToString(hash[:])
}
