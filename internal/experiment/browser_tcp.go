package experiment

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
)

// BrowserTCPMethod identifies methods implemented by interception of packets
// belonging to the application's browser proxy sockets.
func BrowserTCPMethod(id int) bool {
	switch id {
	case 6, 8, 9, 10, 11, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 35, 36, 47, 48, 49, 55, 56, 57:
		return true
	}
	return false
}

// BrowserTCPReceiverMethod operates after a reply has reached the local host.
// It does not change the reply on the path from the remote server to this host.
func BrowserTCPReceiverMethod(id int) bool {
	return id >= 14 && id <= 19 || id == 23
}

// BrowserTCPReceiverUsesLoopbackInjection reports whether a receiver method
// injects preceding inbound packets through the loopback interface before
// replacing the queued genuine reply.
func BrowserTCPReceiverUsesLoopbackInjection(id, variant int) bool {
	switch id {
	case 14, 16, 19, 23:
		return true
	case 18:
		return variant != 1
	}
	return false
}

// BrowserTCPMethodRequirements excludes recording artifacts and operations
// which cannot be enforced on a client-owned socket.
func BrowserTCPMethodRequirements(c Config) ([]string, bool) {
	if !BrowserTCPMethod(c.Method) {
		return nil, false
	}
	method, err := MethodByID(c.Method)
	if err != nil || c.Variant < 0 || c.Variant >= len(method.Variants) {
		return []string{"Select a registered TCP method variant"}, true
	}
	switch c.Method {
	case 47:
		if c.Variant == 8 {
			return []string{"Simultaneous-flow variant requires separately coordinated browser connections"}, true
		}
	case 48:
		switch c.Variant {
		case 5:
			return []string{"A truncated capture is a recording condition, not a browser wire operation"}, true
		case 8:
			return []string{"Reassembly timeout requires a timed packet scheduler"}, true
		case 9:
			return []string{"Select the IP version through the destination; changing an established connection's IP family is unsupported"}, true
		}
	case 49:
		if c.Variant == 9 {
			return []string{"A truncated IPv6 capture is a recording condition, not a complete browser wire packet"}, true
		}
	case 55:
		if c.Variant == 12 {
			return []string{"A truncated urgent packet is a recording condition, not a complete browser wire packet"}, true
		}
		if c.Variant == 14 || c.Variant == 15 {
			return []string{"Peer urgent-data application delivery policy cannot be selected by a browser client socket"}, true
		}
	case 56:
		if c.Variant != 0 && c.Variant != 2 {
			return []string{"SYN payload requires a TCP Fast Open socket which owns the transmitted bytes; packet replacement cannot synchronize kernel sequence state"}, true
		}
	case 57:
		switch c.Variant {
		case 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 16:
			return []string{"This MSS variant specifies peer behavior or synthetic capture/MTU conditions; it cannot be enforced by a client browser adapter"}, true
		}
	}
	if c.TCPResearch != nil {
		v := c.TCPResearch
		if v.ApplicationMode != "" || v.CookieState != "" && v.CookieState != "absent" {
			return []string{"Peer application policy and TCP Fast Open cookie options are not implemented by this browser adapter"}, true
		}
		if (c.Method == 49 || c.Method == 57 && c.Variant == 1) && v.IPVersion == 4 || (c.Method == 48 || c.Method == 57 && c.Variant != 1) && v.IPVersion == 6 {
			return []string{"Selected IP family conflicts with the browser method variant"}, true
		}
		if v.ServerMSS != nil || v.PathMTU != 0 || v.CaptureOffload != "" && v.CaptureOffload != "unknown" {
			return []string{"Remote MSS, path MTU and capture offload assumptions are not controls on a browser socket"}, true
		}
	}
	return nil, true
}

// BrowserTCPPacketAction contains packet insertions or replacements, in their
// required order. Replace with no packets is a selective drop.
type BrowserTCPPacketAction struct {
	Packets   [][]byte
	Replace   bool
	Operation string
}

type BrowserTCPPacketObservation struct {
	Direction, OriginalSHA256, Operation string
	OriginalChecksumNormalizedSHA256     string
	CandidateSHA256                      []string
	CandidateChecksumNormalizedSHA256    []string
	Dropped                              bool
	At                                   time.Time
}

type BrowserTCPAdapterReport struct {
	Method, Variant                                                        int
	Client, Server                                                         string
	PacketsSeen, Operations, PacketsTransmitted                            int
	PacketsInjectedLocally, PacketsReplacedLocally, InboundVerdictsApplied int
	ReceiverResetsObserved                                                 int
	Errors                                                                 []string
	Observations                                                           []BrowserTCPPacketObservation
}

// BrowserTCPTransformer is instantiated per owned connection. The kernel keeps
// TCP sequence ownership; replacements divide its bytes without inventing a
// second application stream. This object never transmits a packet itself.
type BrowserTCPTransformer struct {
	config                      Config
	mu                          sync.Mutex
	synDone, dataDone, ackDone  bool
	nextServer                  uint32
	haveServerNext              bool
	peerWindow                  uint32
	peerScale                   uint8
	peerSYN                     bool
	inboundControlDone          bool
	clientSYNSeen, receiverDone bool
	clientInitialSeq            uint32
	report                      BrowserTCPAdapterReport
}

func NewBrowserTCPTransformer(c Config) (*BrowserTCPTransformer, error) {
	missing, handled := BrowserTCPMethodRequirements(c)
	if !handled {
		return nil, fmt.Errorf("method %d has no browser TCP packet adapter", c.Method)
	}
	if len(missing) != 0 {
		return nil, fmt.Errorf("%s", missing[0])
	}
	return &BrowserTCPTransformer{config: c, report: BrowserTCPAdapterReport{Method: c.Method, Variant: c.Variant, Errors: []string{}, Observations: []BrowserTCPPacketObservation{}}}, nil
}

func (t *BrowserTCPTransformer) Snapshot() BrowserTCPAdapterReport {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.report
	out.Errors = append([]string{}, out.Errors...)
	out.Observations = append([]BrowserTCPPacketObservation{}, out.Observations...)
	for i := range out.Observations {
		out.Observations[i].CandidateSHA256 = append([]string{}, out.Observations[i].CandidateSHA256...)
		out.Observations[i].CandidateChecksumNormalizedSHA256 = append([]string{}, out.Observations[i].CandidateChecksumNormalizedSHA256...)
	}
	return out
}

func (t *BrowserTCPTransformer) RecordTransmission(count int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.report.PacketsTransmitted += count
	if err != nil && len(t.report.Errors) < 32 {
		t.report.Errors = append(t.report.Errors, err.Error())
	}
}

func (t *BrowserTCPTransformer) RecordTransmissionPackets(packets [][]byte, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.report.PacketsTransmitted += len(packets)
	if len(packets) > 0 && len(t.report.Observations) > 0 && t.report.Operations <= len(t.report.Observations) {
		last := &t.report.Observations[len(t.report.Observations)-1]
		if last.Direction == "outbound" {
			rawHashes := make([]string, 0, len(packets))
			normHashes := make([]string, 0, len(packets))
			for _, pkt := range packets {
				rawHashes = append(rawHashes, hashBytes(pkt))
				normHashes = append(normHashes, BrowserTCPReceiverPacketHash(pkt))
			}
			last.CandidateSHA256 = rawHashes
			last.CandidateChecksumNormalizedSHA256 = normHashes
		}
	}
	if err != nil && len(t.report.Errors) < 32 {
		t.report.Errors = append(t.report.Errors, err.Error())
	}
}

// RecordInboundDelivery records successful queue verdicts and local injections
// separately from packets transmitted toward the remote endpoint.
func (t *BrowserTCPTransformer) RecordInboundDelivery(injected, replaced int, applied bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.report.PacketsInjectedLocally += injected
	t.report.PacketsReplacedLocally += replaced
	if applied {
		t.report.InboundVerdictsApplied++
	}
	if err != nil && len(t.report.Errors) < 32 {
		t.report.Errors = append(t.report.Errors, err.Error())
	}
}

// Transform consumes a complete IP packet after the caller has verified socket
// ownership and direction. Later TCP retransmissions are intentionally left to
// the kernel; reports distinguish attempted operations from delivered bytes.
func (t *BrowserTCPTransformer) Transform(raw []byte, inbound bool) (BrowserTCPPacketAction, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.report.PacketsSeen++
	var action BrowserTCPPacketAction
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil {
		return action, err
	}
	if t.report.Client == "" {
		t.report.Client, t.report.Server = browserTCPPacketEndpoints(ip, tcp)
		if inbound {
			t.report.Client, t.report.Server = t.report.Server, t.report.Client
		}
	}
	if inbound {
		if BrowserTCPReceiverMethod(t.config.Method) && !t.receiverDone && t.clientSYNSeen && tcp.SYN && tcp.ACK && !tcp.RST && !tcp.FIN && tcp.Ack == t.clientInitialSeq+1 {
			action, err = t.receiverHandshake(ip, tcp)
			if err != nil {
				return BrowserTCPPacketAction{}, err
			}
			t.receiverDone = true
		}
		if t.config.Method == 35 && !t.inboundControlDone {
			t.inboundControlDone = true
			action.Operation = "PRESERVED_PACKET_WITH_ACTIVE_CLOSURE_FILTER"
		}
		if tcp.SYN && tcp.ACK {
			t.nextServer = tcp.Seq + 1
			t.haveServerNext = true
			t.peerSYN = true
			t.peerWindow = uint32(tcp.Window)
			for _, option := range tcp.Options {
				if option.OptionType == layers.TCPOptionKindWindowScale && len(option.OptionData) == 1 {
					t.peerScale = min(option.OptionData[0], 14)
				}
			}
		} else if tcp.ACK && !tcp.RST {
			t.peerWindow = uint32(tcp.Window) << t.peerScale
		}
		// A cumulative ACK from the client is the authoritative receive point.
		// We never infer endpoint delivery merely from observing server payload.
		closure := tcp.RST
		if t.config.Variant%3 == 2 {
			closure = tcp.FIN
		}
		if t.config.Method == 35 && closure {
			action.Operation = "PRESERVED_CLOSURE_OR_INSUFFICIENT_SEQUENCE_EVIDENCE"
			if t.haveServerNext && tcp.Seq != t.nextServer && int32(tcp.Seq-t.nextServer) < 0 {
				action.Replace = true
				action.Operation = "SUPPRESSED_STALE_CLOSURE_BEHIND_ACKNOWLEDGED_RECEIVE_SEQUENCE"
			}
		}
	} else {
		if tcp.SYN && !tcp.ACK && !tcp.RST {
			t.clientSYNSeen = true
			t.clientInitialSeq = tcp.Seq
		}
		if BrowserTCPReceiverMethod(t.config.Method) && t.receiverDone && tcp.RST {
			t.report.ReceiverResetsObserved++
		}
		if tcp.ACK {
			t.nextServer = tcp.Ack
			t.haveServerNext = true
		}
		if tcp.SYN && !tcp.ACK && !t.synDone {
			t.synDone = true
			action, err = t.handshake(ip, tcp)
		} else if tcp.ACK && !tcp.SYN && !tcp.RST && !tcp.FIN && len(tcp.Payload) == 0 && !t.ackDone && t.config.Method == 22 {
			t.ackDone = true
			count := 9
			if t.config.Variant == 8 || t.config.Variant == 10 {
				count = t.config.Variant
			}
			action.Operation = "HANDSHAKE_ACK_COPIES"
			// Queued outbound packets can carry a checksum-offload seed. Raw
			// insertions need a complete checksum before they leave the socket.
			wire, wireErr := browserEncodeTCP(ip, cloneBrowserTCP(tcp), nil)
			if wireErr != nil {
				return BrowserTCPPacketAction{}, wireErr
			}
			for i := 0; i < count-1; i++ {
				action.Packets = append(action.Packets, append([]byte(nil), wire...))
			}
		} else if len(tcp.Payload) > 0 && !tcp.SYN && !t.dataDone {
			t.dataDone = true
			action, err = t.data(ip, tcp, raw)
		}
	}
	if err != nil {
		return BrowserTCPPacketAction{}, err
	}
	if action.Operation != "" {
		t.report.Operations++
		if len(t.report.Observations) < 64 {
			o := BrowserTCPPacketObservation{Direction: "outbound", OriginalSHA256: hashBytes(raw), OriginalChecksumNormalizedSHA256: BrowserTCPReceiverPacketHash(raw), Operation: action.Operation, Dropped: action.Replace && len(action.Packets) == 0, At: time.Now().UTC()}
			if inbound {
				o.Direction = "inbound"
			}
			for _, p := range action.Packets {
				o.CandidateSHA256 = append(o.CandidateSHA256, hashBytes(p))
				o.CandidateChecksumNormalizedSHA256 = append(o.CandidateChecksumNormalizedSHA256, BrowserTCPReceiverPacketHash(p))
			}
			t.report.Observations = append(t.report.Observations, o)
		}
	}
	return action, nil
}

// BrowserTCPReceiverPacketHash canonicalizes only TCP checksum completion.
// AF_PACKET may retain an offload seed while LOCAL_IN sees the complete sum.
// All tuple, flags, sequence, options, payload and IP bytes remain unchanged.
func BrowserTCPReceiverPacketHash(raw []byte) string {
	ip, _, err := browserDecodeTCP(raw)
	if err != nil {
		return ""
	}
	offset := 40
	if raw[0]>>4 == 4 {
		offset = int(raw[0]&15) * 4
	} else if raw[6] != byte(layers.IPProtocolTCP) {
		return ""
	}
	if len(raw) < offset+20 {
		return ""
	}
	copy := append([]byte(nil), raw...)
	copy[offset+16], copy[offset+17] = 0, 0
	sum := packet.TCPChecksum(net.IP(ip.NetworkFlow().Src().Raw()), net.IP(ip.NetworkFlow().Dst().Raw()), copy[offset:])
	binary.BigEndian.PutUint16(copy[offset+16:offset+18], sum)
	return hashBytes(copy)
}

func browserDecodeTCP(raw []byte) (gopacket.NetworkLayer, *layers.TCP, error) {
	if len(raw) < 20 {
		return nil, nil, fmt.Errorf("short IP packet")
	}
	typ := layers.LayerTypeIPv4
	if raw[0]>>4 == 6 {
		typ = layers.LayerTypeIPv6
	} else if raw[0]>>4 != 4 {
		return nil, nil, fmt.Errorf("unknown IP version")
	}
	p := gopacket.NewPacket(raw, typ, gopacket.Default)
	tcp, ok := p.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok || p.ErrorLayer() != nil {
		return nil, nil, fmt.Errorf("packet is not complete TCP")
	}
	return p.NetworkLayer(), tcp, nil
}

func browserTCPPacketEndpoints(ip gopacket.NetworkLayer, tcp *layers.TCP) (string, string) {
	return net.JoinHostPort(ip.NetworkFlow().Src().String(), strconv.Itoa(int(tcp.SrcPort))),
		net.JoinHostPort(ip.NetworkFlow().Dst().String(), strconv.Itoa(int(tcp.DstPort)))
}

var browserIPv4PacketID atomic.Uint32

func browserEncodeTCP(network gopacket.NetworkLayer, tcp layers.TCP, payload []byte) ([]byte, error) {
	b := gopacket.NewSerializeBuffer()
	var n gopacket.SerializableLayer
	switch ip := network.(type) {
	case *layers.IPv4:
		v := *ip
		v.FragOffset = 0
		// IP_HDRINCL fills zero IDs itself, preventing exact capture matching.
		// Allocate a distinct explicit ID, also keeping simultaneous fragmented
		// browser connections from sharing the same reassembly identity.
		if v.Id == 0 {
			for v.Id == 0 {
				v.Id = uint16(browserIPv4PacketID.Add(1))
			}
		}
		v.Options = append([]layers.IPv4Option{}, ip.Options...)
		n = &v
		if err := tcp.SetNetworkLayerForChecksum(&v); err != nil {
			return nil, err
		}
	case *layers.IPv6:
		if ip.NextHeader != layers.IPProtocolTCP {
			return nil, fmt.Errorf("existing IPv6 extension chain requires a dedicated serializer")
		}
		v := *ip
		n = &v
		if err := tcp.SetNetworkLayerForChecksum(&v); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported TCP network layer")
	}
	if err := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, n, &tcp, gopacket.Payload(payload)); err != nil {
		return nil, err
	}
	return append([]byte(nil), b.Bytes()...), nil
}

func cloneBrowserTCP(tcp *layers.TCP) layers.TCP {
	c := *tcp
	c.Options = append([]layers.TCPOption{}, tcp.Options...)
	return c
}

func (t *BrowserTCPTransformer) handshake(ip gopacket.NetworkLayer, tcp *layers.TCP) (BrowserTCPPacketAction, error) {
	c := t.config
	a := BrowserTCPPacketAction{}
	add := func(q layers.TCP, p []byte) error {
		raw, err := browserEncodeTCP(ip, q, p)
		if err == nil {
			a.Packets = append(a.Packets, raw)
		}
		return err
	}
	q := cloneBrowserTCP(tcp)
	switch c.Method {
	case 8:
		q.Seq = 700000
		q.Ack = 0
		a.Operation = "FALSE_SYN_BEFORE_GENUINE_SYN"
		return a, add(q, nil)
	case 11:
		q.Seq = 700000
		q.ACK = true
		q.Ack = 0
		a.Operation = "FALSE_SYN_ACK_BEFORE_GENUINE_SYN"
		return a, add(q, nil)
	case 21:
		q.SYN = false
		q.FIN = true
		q.ACK = false
		q.Ack = 0
		q.Options = nil
		q.Padding = nil
		a.Operation = "FIN_COPIES_BEFORE_GENUINE_SYN"
		n := c.Variant
		if n < 1 || n > 3 {
			n = 2
		}
		for i := 0; i < n; i++ {
			if err := add(q, nil); err != nil {
				return a, err
			}
		}
	case 36:
		a.Operation = "TRIPLE_SYN_SEQUENCE"
		if c.Variant == 3 {
			return a, nil
		}
		a.Replace = true
		seqs := []uint32{tcp.Seq, tcp.Seq + 1001, tcp.Seq}
		if c.Variant == 1 {
			seqs[1] = tcp.Seq
		}
		if c.Variant == 2 {
			seqs[0], seqs[1] = seqs[1], seqs[0]
		}
		for _, seq := range seqs {
			q.Seq = seq
			if err := add(q, nil); err != nil {
				return a, err
			}
		}
	case 56:
		a.Operation = "ORDINARY_HANDSHAKE_WITHOUT_SYN_PAYLOAD_CONTROL"
	case 57:
		a.Operation = "CLIENT_MSS_ADVERTISEMENT"
		if c.Variant == 1 {
			if _, ok := ip.(*layers.IPv6); !ok {
				return a, fmt.Errorf("IPv6 MSS variant requires an IPv6 destination")
			}
		}
		value := uint16(1460)
		if v := c.TCPResearch; v != nil && v.ClientMSS != nil {
			value = *v.ClientMSS
		}
		if c.Variant == 4 {
			value = 536
		}
		options := []layers.TCPOption{}
		for _, o := range q.Options {
			if o.OptionType == layers.TCPOptionKindEndList {
				break
			}
			if o.OptionType != layers.TCPOptionKindMSS {
				options = append(options, o)
			}
		}
		switch c.Variant {
		case 2:
		case 14:
			options = append(options, layers.TCPOption{OptionType: 2, OptionLength: 3, OptionData: []byte{1}})
		case 15:
			options = append(options, mssOption(0))
		default:
			options = append(options, mssOption(value))
		}
		q.Options = options
		q.Padding = nil
		a.Replace = true
		return a, add(q, nil)
	}
	return a, nil
}

func (t *BrowserTCPTransformer) data(ip gopacket.NetworkLayer, tcp *layers.TCP, raw []byte) (BrowserTCPPacketAction, error) {
	c := t.config
	a := BrowserTCPPacketAction{}
	q := cloneBrowserTCP(tcp)
	add := func(x layers.TCP, p []byte) error {
		r, err := browserEncodeTCP(ip, x, p)
		if err == nil {
			a.Packets = append(a.Packets, r)
		}
		return err
	}
	corruptLast := func() {
		r := a.Packets[len(a.Packets)-1]
		at := 40
		if r[0]>>4 == 4 {
			at = int(r[0]&15) * 4
		}
		r[at+16] ^= 1
	}
	switch c.Method {
	case 9:
		if !t.peerSYN {
			return a, fmt.Errorf("out-of-window insertion requires this socket's captured peer handshake and receive window")
		}
		q.Seq += t.peerWindow + 1
		if c.Variant == 1 {
			q.Seq = tcp.Seq
		}
		a.Operation = "OUT_OF_WINDOW_INSERTION"
		network := ip
		if c.Variant == 3 {
			switch v := ip.(type) {
			case *layers.IPv4:
				copy := *v
				copy.TTL = 1
				network = &copy
			case *layers.IPv6:
				copy := *v
				copy.HopLimit = 1
				network = &copy
			}
		}
		decoyPayload := tcp.Payload
		if len(decoyPayload) > 1400 {
			decoyPayload = decoyPayload[:1400]
		}
		raw, err := browserEncodeTCP(network, q, decoyPayload)
		if err != nil {
			return a, err
		}
		a.Packets = append(a.Packets, raw)
		if c.Variant == 2 {
			corruptLast()
		}
		return a, nil
	case 10, 11:
		q.RST = true
		q.SYN = false
		q.FIN = false
		q.ACK = false
		q.Ack = 0
		q.PSH = false
		a.Operation = "INVALID_CHECKSUM_RST_INSERTION"
		if err := add(q, nil); err != nil {
			return a, err
		}
		corruptLast()
	case 20:
		a.Operation = "INVALID_CHECKSUM_HTTP_FINGERPRINT"
		if err := add(q, []byte("GET testing123")); err != nil {
			return a, err
		}
		corruptLast()
	case 6:
		a.Operation = "IN_ORDER_TCP_DATA_OVERLAP"
		a.Replace = true
		// Use the actual queued browser bytes for the genuine segment and preserve
		// the method's explicit conflicting/adjacent controls as separate segments.
		if err := add(q, tcp.Payload); err != nil {
			return a, err
		}
		decoy := []byte("OVERLAP")
		q.Seq = tcp.Seq + 4
		switch c.Variant {
		case 1:
			q.Seq = tcp.Seq
			decoy = tcp.Payload
		case 2:
			q.Seq = tcp.Seq + uint32(len(tcp.Payload))
			decoy = []byte("ADJACENT")
		case 4:
			q.Seq = tcp.Seq + uint32(len(tcp.Payload)) + 4
			decoy = []byte("AFTER_GAP")
		case 5:
			q.Seq = tcp.Seq
			decoy = []byte("SYNTHETIC_DECOY")
		}
		if err := add(q, decoy); err != nil {
			return a, err
		}
		if c.Variant == 3 || c.Variant == 4 || c.Variant == 5 {
			a.Packets[0], a.Packets[1] = a.Packets[1], a.Packets[0]
		}
	case 47:
		a.Operation = "ACTUAL_BROWSER_TCP_SEGMENT_RANGES"
		a.Replace = true
		width := c.SegmentSize
		if width <= 0 {
			width = max(7, (len(tcp.Payload)+255)/256)
		}
		if c.Variant == 0 {
			width = len(tcp.Payload)
		}
		if (len(tcp.Payload)+width-1)/width > 256 {
			return a, fmt.Errorf("browser segment plan exceeds 256 packets")
		}
		for pos := 0; pos < len(tcp.Payload); pos += width {
			n := min(width, len(tcp.Payload)-pos)
			q.Seq = tcp.Seq + uint32(pos)
			q.PSH = tcp.PSH && pos+n == len(tcp.Payload)
			q.FIN = tcp.FIN && pos+n == len(tcp.Payload)
			if err := add(q, tcp.Payload[pos:pos+n]); err != nil {
				return a, err
			}
		}
		switch c.Variant {
		case 2:
			for i, j := 0, len(a.Packets)-1; i < j; i, j = i+1, j-1 {
				a.Packets[i], a.Packets[j] = a.Packets[j], a.Packets[i]
			}
		case 3, 4:
			a.Packets = append(a.Packets, append([]byte(nil), a.Packets[0]...))
		case 5:
			if len(a.Packets) < 2 {
				return a, fmt.Errorf("missing-segment experiment requires at least two segments")
			}
			a.Packets = a.Packets[:len(a.Packets)-1]
		case 6, 7:
			q.Seq = tcp.Seq + uint32(min(4, len(tcp.Payload)-1))
			decoy := []byte("CONFLICT")
			if c.Variant == 7 {
				q.Seq = tcp.Seq
				decoy = []byte("SYNTHETIC_DECOY")
			}
			if err := add(q, decoy); err != nil {
				return a, err
			}
			if c.Variant == 7 {
				last := len(a.Packets) - 1
				a.Packets = append([][]byte{a.Packets[last]}, a.Packets[:last]...)
			}
		}
	case 48:
		a.Operation = "REAL_BROWSER_IP_FRAGMENTATION"
		if c.Variant == 0 {
			return a, nil
		}
		if _, ok := ip.(*layers.IPv4); !ok {
			return a, fmt.Errorf("browser IP fragmentation currently requires an IPv4 destination")
		}
		// The original queued segment may still need checksum offloading.
		// Fragment the complete wire segment so the remote reassembly has a
		// valid TCP checksum even though raw sockets bypass that offload work.
		wire, err := browserEncodeTCP(ip, q, tcp.Payload)
		if err != nil {
			return a, err
		}
		a.Replace = true
		ihl := int(wire[0]&15) * 4
		body := wire[ihl:]
		split := (len(body) / 2) / 8 * 8
		if split < 24 {
			split = 24
		}
		if split >= len(body) {
			return a, fmt.Errorf("TCP packet is too short for this fragment plan")
		}
		makeFragment := func(data []byte, offset int, more bool) []byte {
			r := append([]byte(nil), wire[:ihl]...)
			r = append(r, data...)
			binary.BigEndian.PutUint16(r[2:], uint16(len(r)))
			bits := uint16(offset / 8)
			if more {
				bits |= 0x2000
			}
			binary.BigEndian.PutUint16(r[6:], bits)
			r[10] = 0
			r[11] = 0
			binary.BigEndian.PutUint16(r[10:], ipChecksum(r[:ihl]))
			return r
		}
		a.Packets = [][]byte{makeFragment(body[:split], 0, true), makeFragment(body[split:], split, false)}
		switch c.Variant {
		case 2:
			a.Packets[0], a.Packets[1] = a.Packets[1], a.Packets[0]
		case 3:
			a.Packets = append(a.Packets, append([]byte(nil), a.Packets[0]...))
		case 4:
			a.Packets = a.Packets[:1]
		case 6:
			a.Packets[0] = makeFragment(body[:split-1], 0, true)
		case 7:
			conflict := append([]byte(nil), body[split-8:]...)
			conflict[0] ^= 1
			a.Packets[1] = makeFragment(conflict, split-8, false)
		}
	case 49:
		a.Operation = "REAL_BROWSER_IPV6_EXTENSION_HEADERS"
		if _, ok := ip.(*layers.IPv6); !ok {
			return a, fmt.Errorf("IPv6 extension adapter requires an IPv6 destination")
		}
		if c.Variant == 0 {
			return a, nil
		}
		if len(raw) < 60 {
			return a, fmt.Errorf("short IPv6 TCP packet")
		}
		wire, err := browserEncodeTCP(ip, q, tcp.Payload)
		if err != nil {
			return a, err
		}
		r := append([]byte(nil), wire[:40]...)
		body := append([]byte(nil), wire[40:]...)
		extension := []byte{6, 0, 0, 0, 0, 0, 0, 0}
		next := byte(60)
		switch c.Variant {
		case 1:
			next = 0
			extension = append([]byte{60, 0, 0, 0, 0, 0, 0, 0}, extension...)
		case 3:
			next = 0
		case 4, 5:
			next = 44
			extension = []byte{6, 0, 0, 0, 0x4d, 0x44, 0, 1}
			if c.Variant == 4 {
				extension[3] = 1
			}
		case 6:
			next = 43
			extension = append([]byte{60, 0, 0, 0, 0, 0, 0, 0}, extension...)
		case 7:
			next = 253
			extension = nil
		case 8:
			extension[1] = 255
		case 10:
			extension = append([]byte{0, 0, 0, 0, 0, 0, 0, 0}, extension...)
		}
		r[6] = next
		r = append(r, extension...)
		r = append(r, body...)
		binary.BigEndian.PutUint16(r[4:], uint16(len(r)-40))
		a.Replace = true
		a.Packets = [][]byte{r}
	case 55:
		a.Operation = "REAL_BROWSER_TCP_URGENT_POINTER"
		if c.Variant == 0 {
			return a, nil
		}
		q.URG = c.Variant != 1
		q.Urgent = 4
		switch c.Variant {
		case 3:
			q.Urgent = 1
		case 4:
			q.Urgent = uint16(len(tcp.Payload))
		case 10:
			q.Urgent = 0
		case 11:
			q.Urgent = 65535
		}
		if v := c.TCPResearch; v != nil && v.UrgentPointer != nil {
			q.Urgent = *v.UrgentPointer
		}
		a.Replace = true
		if c.Variant == 5 || c.Variant == 6 || c.Variant == 13 {
			split := max(1, len(tcp.Payload)/2)
			q.Urgent = uint16(len(tcp.Payload))
			if err := add(q, tcp.Payload[:split]); err != nil {
				return a, err
			}
			q.Seq += uint32(split)
			q.URG = false
			q.Urgent = 0
			if c.Variant != 13 {
				if err := add(q, tcp.Payload[split:]); err != nil {
					return a, err
				}
			}
			if c.Variant == 6 && len(a.Packets) == 2 {
				a.Packets[0], a.Packets[1] = a.Packets[1], a.Packets[0]
			}
		} else {
			if err := add(q, tcp.Payload); err != nil {
				return a, err
			}
		}
		switch c.Variant {
		case 7:
			a.Packets = append(a.Packets, append([]byte(nil), a.Packets[0]...))
		case 8, 9:
			q.PSH = false
			q.Urgent = 8
			if c.Variant == 9 {
				q.Urgent = 2
			}
			if err := add(q, nil); err != nil {
				return a, err
			}
		}
	}
	return a, nil
}

// BrowserTCPPacketMatches checks the remote endpoint before a caller considers
// a queued packet. Socket ownership must additionally be checked by the caller.
func BrowserTCPPacketMatches(raw []byte, target net.IP, port uint16, inbound bool) bool {
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil {
		return false
	}
	if inbound {
		return net.IP(ip.NetworkFlow().Src().Raw()).Equal(target) && uint16(tcp.SrcPort) == port
	}
	return net.IP(ip.NetworkFlow().Dst().Raw()).Equal(target) && uint16(tcp.DstPort) == port
}
