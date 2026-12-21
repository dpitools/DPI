//go:build linux

package experiment

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"

	nfqueue "github.com/florianl/go-nfqueue/v2"
	"github.com/google/nftables"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
	"medodpi/internal/packet"
)

// BrowserTCPInterceptor queues only sockets carrying this session's random
// socket mark. ConfigureDialer applies that mark before the first SYN. The
// temporary table never matches a destination globally or another application's
// sockets. Raw insertions use a different mark to avoid recursively queuing.
type BrowserTCPInterceptor struct {
	config                   Config
	ctx                      context.Context
	cancel                   context.CancelFunc
	queue                    *nfqueue.Nfqueue
	table                    string
	ownerMark, injectionMark uint32
	mu                       sync.Mutex
	transformers             map[string]*BrowserTCPTransformer
	errors                   []string
	closing                  bool
	closeOnce                sync.Once
	closeErr                 error
}

func StartBrowserTCPInterceptor(ctx context.Context, c Config) (*BrowserTCPInterceptor, error) {
	if _, err := NewBrowserTCPTransformer(c); err != nil {
		return nil, err
	}
	var identity [16]byte
	if _, err := rand.Read(identity[:]); err != nil {
		return nil, err
	}
	number := uint16(20000 + int(binary.BigEndian.Uint16(identity[:2]))%30000)
	ownerMark := binary.BigEndian.Uint32(identity[2:6]) | 0x80000000
	ctx, cancel := context.WithCancel(ctx)
	interceptor := &BrowserTCPInterceptor{config: c, ctx: ctx, cancel: cancel, table: fmt.Sprintf("medodpi_browser_%x", identity[6:]), ownerMark: ownerMark, injectionMark: ownerMark ^ 0x40000000, transformers: map[string]*BrowserTCPTransformer{}, errors: []string{}}
	queue, err := nfqueue.Open(&nfqueue.Config{NfQueue: number, MaxPacketLen: 65535, MaxQueueLen: 1024, AfFamily: unix.AF_UNSPEC, Copymode: nfqueue.NfQnlCopyPacket, Flags: nfqueue.NfQaCfgFlagFailOpen, WriteTimeout: 100 * time.Millisecond})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open browser TCP interception queue: %w", err)
	}
	interceptor.queue = queue
	// A heavily split ClientHello can produce hundreds of ACKs while the
	// callback transmits its segments. Keep their queue metadata buffered
	// until the callback can consume it, rather than losing the listener.
	if err = queue.Con.SetReadBuffer(4 << 20); err != nil {
		cancel()
		_ = queue.Close()
		return nil, fmt.Errorf("buffer browser TCP interception queue: %w", err)
	}
	if err = queue.RegisterWithErrorFunc(ctx, interceptor.packet, func(err error) int {
		interceptor.mu.Lock()
		closing := interceptor.closing
		interceptor.mu.Unlock()
		if ctx.Err() == nil && !closing {
			interceptor.recordError(err)
		}
		return 1
	}); err != nil {
		cancel()
		_ = queue.Close()
		return nil, fmt.Errorf("bind browser TCP interception queue: %w", err)
	}
	if err = interceptor.install(number); err != nil {
		cancel()
		_ = queue.Close()
		_ = interceptor.remove()
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		_ = interceptor.Close()
		return nil, err
	}
	go func() { <-ctx.Done(); _ = interceptor.Close() }()
	return interceptor, nil
}

// Network chooses a socket family only when the selected operation requires it.
func (i *BrowserTCPInterceptor) Network() string {
	if i.config.Method == 49 || i.config.Method == 57 && i.config.Variant == 1 {
		return "tcp6"
	}
	if i.config.Method == 48 {
		return "tcp4"
	}
	if i.config.Method == 57 {
		return "tcp4"
	}
	if i.config.TCPResearch != nil {
		switch i.config.TCPResearch.IPVersion {
		case 4:
			return "tcp4"
		case 6:
			return "tcp6"
		}
	}
	return "tcp4"
}

func (i *BrowserTCPInterceptor) ConfigureDialer(dialer *net.Dialer) {
	oldContext, old := dialer.ControlContext, dialer.Control
	dialer.ControlContext = func(ctx context.Context, network, address string, raw syscall.RawConn) error {
		if oldContext != nil {
			if err := oldContext(ctx, network, address, raw); err != nil {
				return err
			}
		} else if old != nil {
			if err := old(network, address, raw); err != nil {
				return err
			}
		}
		var socketErr error
		if err := raw.Control(func(fd uintptr) {
			socketErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, int(i.ownerMark))
		}); err != nil {
			return err
		}
		if socketErr != nil {
			return fmt.Errorf("mark owned browser TCP socket: %w", socketErr)
		}
		return nil
	}
}

func (i *BrowserTCPInterceptor) recordError(err error) {
	if err == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.errors) < 64 {
		i.errors = append(i.errors, err.Error())
	}
}

func (i *BrowserTCPInterceptor) Snapshot() ([]BrowserTCPAdapterReport, []string) {
	i.mu.Lock()
	transformers := make([]*BrowserTCPTransformer, 0, len(i.transformers))
	for _, t := range i.transformers {
		transformers = append(transformers, t)
	}
	errors := append([]string{}, i.errors...)
	i.mu.Unlock()
	reports := make([]BrowserTCPAdapterReport, 0, len(transformers))
	for _, t := range transformers {
		reports = append(reports, t.Snapshot())
	}
	return reports, errors
}

func (i *BrowserTCPInterceptor) packet(attribute nfqueue.Attribute) int {
	if attribute.PacketID == nil {
		return 0
	}
	verdict := nfqueue.NfAccept
	var transformer *BrowserTCPTransformer
	var altered []byte
	inboundOperation := false
	injected := 0
	if attribute.Payload != nil && attribute.Hook != nil {
		raw := append([]byte(nil), (*attribute.Payload)...)
		inbound := *attribute.Hook == unix.NF_INET_LOCAL_IN
		ip, tcp, err := browserDecodeTCP(raw)
		if err != nil {
			i.recordError(err)
		} else {
			client, server := browserTCPPacketEndpoints(ip, tcp)
			if inbound {
				client, server = server, client
			}
			key := client + ">" + server
			i.mu.Lock()
			transformer = i.transformers[key]
			closing := i.closing
			if !closing && transformer == nil {
				if len(i.transformers) >= 256 {
					err = fmt.Errorf("browser TCP connection limit reached; owned socket was left unmodified")
				} else {
					transformer, err = NewBrowserTCPTransformer(i.config)
					if err == nil {
						i.transformers[key] = transformer
					}
				}
			}
			i.mu.Unlock()
			if err != nil {
				i.recordError(err)
			} else if transformer != nil && !closing {
				action, transformErr := transformer.Transform(raw, inbound)
				if transformErr != nil {
					transformer.RecordTransmission(0, transformErr)
					i.recordError(transformErr)
				} else if inbound {
					inboundOperation = action.Operation != ""
					if action.Replace && len(action.Packets) > 0 {
						// Earlier copies enter the local receive path with a bypass
						// mark. The final packet replaces the queued genuine reply.
						for _, candidate := range action.Packets[:len(action.Packets)-1] {
							if err = i.ctx.Err(); err != nil {
								break
							}
							if _, err = transmitBrowserTCPPacket(candidate, i.injectionMark, "lo"); err != nil {
								break
							}
							injected++
						}
						if err != nil {
							i.recordError(err)
							transformer.RecordInboundDelivery(injected, 0, false, err)
							inboundOperation = false
						} else {
							altered = action.Packets[len(action.Packets)-1]
						}
					} else if action.Replace {
						verdict = nfqueue.NfDrop
					}
				} else if action.Operation != "" {
					var sentPackets [][]byte
					for _, candidate := range action.Packets {
						if err = i.ctx.Err(); err != nil {
							break
						}
						iface := ""
						if attribute.OutDev != nil {
							if device, lookupErr := net.InterfaceByIndex(int(*attribute.OutDev)); lookupErr == nil {
								iface = device.Name
							} else {
								err = lookupErr
								break
							}
						}
						if iface == "" {
							err = fmt.Errorf("kernel did not provide the owned browser socket's egress interface")
							break
						}
						wirePackets, sendErr := transmitBrowserTCPPacket(candidate, i.injectionMark, iface)
						if len(wirePackets) > 0 {
							sentPackets = append(sentPackets, wirePackets...)
						}
						if sendErr != nil {
							err = sendErr
							break
						}
					}
					transformer.RecordTransmissionPackets(sentPackets, err)
					if err != nil {
						i.recordError(err)
					} else if action.Replace {
						verdict = nfqueue.NfDrop
					}
				}
			}
		}
	}
	var verdictErr error
	if altered != nil {
		verdictErr = i.queue.SetVerdictWithOption(*attribute.PacketID, verdict, nfqueue.WithAlteredPacket(altered))
	} else {
		verdictErr = i.queue.SetVerdict(*attribute.PacketID, verdict)
	}
	if inboundOperation && transformer != nil {
		replaced := 0
		if altered != nil && verdictErr == nil {
			replaced = 1
		}
		transformer.RecordInboundDelivery(injected, replaced, verdictErr == nil, verdictErr)
	}
	if err := verdictErr; err != nil {
		i.recordError(err)
		if transformer != nil {
			transformer.RecordTransmission(0, err)
		}
	}
	return 0
}

func transmitBrowserTCPPacket(raw []byte, mark uint32, iface string) ([][]byte, error) {
	if len(raw) < 20 {
		return nil, fmt.Errorf("short browser candidate packet")
	}
	family := unix.AF_INET
	if raw[0]>>4 == 6 {
		family = unix.AF_INET6
		if len(raw) < 40 {
			return nil, fmt.Errorf("short IPv6 browser candidate")
		}
	}
	fd, err := unix.Socket(family, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
	if err != nil {
		return nil, fmt.Errorf("open browser raw socket: %w", err)
	}
	defer unix.Close(fd)
	if err = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, int(mark)); err != nil {
		return nil, err
	}
	if err = unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface); err != nil {
		return nil, err
	}
	if family == unix.AF_INET6 {
		if err = unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_HDRINCL, 1); err != nil {
			return nil, err
		}
		var target [16]byte
		copy(target[:], raw[24:40])
		if err = unix.Sendto(fd, raw, 0, &unix.SockaddrInet6{Addr: target}); err != nil {
			return nil, err
		}
		return [][]byte{raw}, nil
	}
	if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
		return nil, err
	}
	var target [4]byte
	copy(target[:], raw[16:20])
	err = unix.Sendto(fd, raw, 0, &unix.SockaddrInet4{Addr: target})
	if errors.Is(err, unix.EMSGSIZE) {
		// Linux GSO/TSO can pass an unsegmented >MTU TCP packet into OUTPUT NFQUEUE.
		// Split the oversized TCP payload into MTU-sized TCP segments so the raw
		// socket can transmit it cleanly on standard 1500-byte Ethernet/Wi-Fi NICs.
		segments, segErr := splitOversizedIPv4TCP(raw, iface)
		if segErr == nil && len(segments) > 1 {
			sent := make([][]byte, 0, len(segments))
			for _, seg := range segments {
				if sendErr := unix.Sendto(fd, seg, 0, &unix.SockaddrInet4{Addr: target}); sendErr != nil {
					return sent, sendErr
				}
				sent = append(sent, seg)
			}
			return sent, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return [][]byte{raw}, nil
}

func splitOversizedIPv4TCP(raw []byte, iface string) ([][]byte, error) {
	if len(raw) < 40 || raw[0]>>4 != 4 {
		return nil, fmt.Errorf("not an IPv4 packet")
	}
	mtu := 1500
	if dev, err := net.InterfaceByName(iface); err == nil && dev.MTU >= 576 {
		mtu = dev.MTU
	}
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil || len(tcp.Payload) == 0 {
		return nil, fmt.Errorf("cannot segment non-payload TCP packet")
	}
	ihl := int(raw[0]&0x0f) * 4
	if ihl < 20 || len(raw) < ihl+20 {
		return nil, fmt.Errorf("short IPv4 TCP header")
	}
	preserveBadChecksum := packet.TCPChecksum(net.IP(raw[12:16]), net.IP(raw[16:20]), raw[ihl:]) != 0
	tcpHeaderLen := int(raw[ihl+12]>>4) * 4
	maxPayload := mtu - ihl - tcpHeaderLen - 16
	if maxPayload < 256 {
		maxPayload = 256
	}
	var out [][]byte
	for off := 0; off < len(tcp.Payload); off += maxPayload {
		end := min(off+maxPayload, len(tcp.Payload))
		q := cloneBrowserTCP(tcp)
		q.Seq = tcp.Seq + uint32(off)
		q.PSH = tcp.PSH && end == len(tcp.Payload)
		seg, encErr := browserEncodeTCP(ip, q, tcp.Payload[off:end])
		if encErr != nil {
			return nil, encErr
		}
		if preserveBadChecksum {
			segIHL := int(seg[0]&0x0f) * 4
			if len(seg) >= segIHL+18 {
				seg[segIHL+16] ^= 1
			}
		}
		out = append(out, seg)
	}
	return out, nil
}

func (i *BrowserTCPInterceptor) install(number uint16) error {
	conn := &nftables.Conn{}
	table := conn.AddTable(&nftables.Table{Name: i.table, Family: nftables.TableFamilyINet})
	policy := nftables.ChainPolicyAccept
	out := conn.AddChain(&nftables.Chain{Name: "output", Table: table, Type: nftables.ChainTypeFilter, Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityFilter, Policy: &policy})
	in := conn.AddChain(&nftables.Chain{Name: "input", Table: table, Type: nftables.ChainTypeFilter, Hooknum: nftables.ChainHookInput, Priority: nftables.ChainPriorityFilter, Policy: &policy})
	mark := make([]byte, 4)
	binary.NativeEndian.PutUint32(mark, i.ownerMark)
	conn.AddRule(&nftables.Rule{Table: table, Chain: out, Exprs: []expr.Any{
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_TCP}},
		&expr.Meta{Key: expr.MetaKeyMARK, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: mark},
		&expr.Queue{Num: number, Flag: expr.QueueFlagBypass, Total: 1},
	}})
	conn.AddRule(&nftables.Rule{Table: table, Chain: in, Exprs: []expr.Any{
		&expr.Meta{Key: expr.MetaKeyMARK, Register: 1}, &expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: binary.NativeEndian.AppendUint32(nil, i.injectionMark)},
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_TCP}},
		&expr.Socket{Key: expr.SocketKeyMark, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: mark},
		&expr.Queue{Num: number, Flag: expr.QueueFlagBypass, Total: 1},
	}})
	if err := conn.Flush(); err != nil {
		return fmt.Errorf("install owned browser TCP interception (CAP_NET_ADMIN required): %w", err)
	}
	return nil
}

func (i *BrowserTCPInterceptor) remove() error {
	conn := &nftables.Conn{}
	tables, err := conn.ListTablesOfFamily(nftables.TableFamilyINet)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if table.Name == i.table {
			conn.DelTable(table)
			return conn.Flush()
		}
	}
	return nil
}

func (i *BrowserTCPInterceptor) Close() error {
	i.closeOnce.Do(func() {
		i.mu.Lock()
		i.closing = true
		i.mu.Unlock()
		// Remove the queue rules while their consumer is still available, then stop
		// callbacks. Fail-open flags keep the owned sockets usable during shutdown.
		removeErr := i.remove()
		i.cancel()
		queueErr := i.queue.Close()
		if removeErr != nil {
			i.closeErr = fmt.Errorf("remove browser TCP interception: %w", removeErr)
		} else {
			i.closeErr = queueErr
		}
	})
	return i.closeErr
}
