//go:build linux

package vpntransport

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	randv2 "math/rand/v2"
	"net"
	"sync"
	"sync/atomic"
	"time"

	nfqueue "github.com/florianl/go-nfqueue/v2"
	"github.com/google/nftables"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

func startPlatform(ctx context.Context, c Config, ip net.IP, update func(func(*Status))) (Status, func() error, error) {
	queue := uint16(20000 + randomUint16(10000))
	mark := uint32(0x4d440000) | uint32(randomUint16(0xffff))
	var identity [12]byte
	if _, err := rand.Read(identity[:]); err != nil {
		return Status{}, nil, err
	}
	table := fmt.Sprintf("medodpi_vpn_%x", identity)
	nf, err := nfqueue.Open(&nfqueue.Config{NfQueue: queue, MaxPacketLen: 65535, MaxQueueLen: 1024, AfFamily: unix.AF_INET, Copymode: nfqueue.NfQnlCopyPacket, Flags: nfqueue.NfQaCfgFlagFailOpen, WriteTimeout: 25 * time.Millisecond})
	if err != nil {
		return Status{}, nil, fmt.Errorf("open NFQUEUE: %w", err)
	}
	status := Status{ID: table, Method: c.Method, Variant: c.Variant, Queue: int(queue)}
	var processed atomic.Bool
	var callbackErrMu sync.Mutex
	callbackErr := ""
	setCallbackError := func(err error) {
		if err != nil {
			callbackErrMu.Lock()
			callbackErr = err.Error()
			callbackErrMu.Unlock()
			update(func(s *Status) { s.Error = err.Error(); s.State = "FAILED" })
		}
	}
	err = nf.RegisterWithErrorFunc(ctx, func(a nfqueue.Attribute) int {
		if a.PacketID == nil {
			return 0
		}
		if a.Payload == nil {
			if err := nf.SetVerdict(*a.PacketID, nfqueue.NfAccept); err != nil {
				setCallbackError(err)
			}
			return 0
		}
		payload := append([]byte(nil), (*a.Payload)...)
		if !processed.Load() && destinationMatches(payload, ip, uint16(c.Port)) {
			candidate, ok, transformErr := method3Decoy(payload, c.Variant, c.DecoySNI)
			if transformErr != nil {
				setCallbackError(transformErr)
			} else if ok {
				if c.Variant != 1 {
					if a.OutDev == nil {
						processed.Store(true)
						setCallbackError(fmt.Errorf("kernel did not provide the selected egress interface; refusing to send a candidate with an unverified route"))
					} else {
						iface, err := net.InterfaceByIndex(int(*a.OutDev))
						if err != nil {
							processed.Store(true)
							setCallbackError(fmt.Errorf("resolve selected egress interface: %w", err))
						} else if err = transmitRaw(candidate, mark, iface.Name); err != nil {
							processed.Store(true)
							setCallbackError(err)
						} else {
							processed.Store(true)
							update(func(s *Status) { s.Interface = iface.Name })
							updateStatus(update, payload, candidate, true)
						}
					}
				} else {
					processed.Store(true)
					if a.OutDev != nil {
						if iface, err := net.InterfaceByIndex(int(*a.OutDev)); err == nil {
							update(func(s *Status) { s.Interface = iface.Name })
						}
					}
					updateStatus(update, payload, candidate, false)
				}
			}
		}
		if err := nf.SetVerdict(*a.PacketID, nfqueue.NfAccept); err != nil {
			setCallbackError(err)
		} else if processed.Load() {
			update(func(s *Status) {
				if s.Error == "" {
					if s.Variant == 1 {
						s.State = "CONTROL_PACKET_OBSERVED_ORIGINAL_ACCEPTED"
					} else {
						s.State = "CANDIDATE_TRANSMITTED_ORIGINAL_ACCEPTED"
					}
				}
			})
		}
		return 0
	}, func(err error) int {
		if ctx.Err() == nil {
			setCallbackError(err)
		}
		return 1
	})
	if err != nil {
		_ = nf.Close()
		return Status{}, nil, fmt.Errorf("bind NFQUEUE: %w", err)
	}
	if err := ctx.Err(); err != nil {
		_ = nf.Close()
		return Status{}, nil, err
	}
	if err := nftInstall(table, ip.String(), c.Port, queue, mark); err != nil {
		_ = nf.Close()
		_ = nftRemove(table)
		return Status{}, nil, err
	}
	// Automatic removal and STOP can overlap. Serialize them so a successful
	// removal cannot race a second delete into a false cleanup failure.
	var removeMu sync.Mutex
	removed := false
	removeRule := func() error {
		removeMu.Lock()
		defer removeMu.Unlock()
		if removed {
			return nil
		}
		if err := nftRemove(table); err != nil {
			return err
		}
		removed = true
		return nil
	}
	if err := ctx.Err(); err != nil {
		_ = removeRule()
		_ = nf.Close()
		return Status{}, nil, err
	}
	stop := func() error {
		// Stop queuing new packets before closing the consumer. A failed rule
		// removal is returned even if closing the netlink socket also fails.
		removeErr := removeRule()
		if err := nf.Close(); err != nil {
			if removeErr != nil {
				return fmt.Errorf("%v; close NFQUEUE: %w", removeErr, err)
			}
			return err
		}
		callbackErrMu.Lock()
		failure := callbackErr
		callbackErrMu.Unlock()
		if failure != "" {
			update(func(s *Status) { s.Error = failure; s.State = "FAILED" })
		}
		if processed.Load() && failure == "" {
			update(func(s *Status) {
				if s.Variant == 1 {
					s.State = "CONTROL_PACKET_OBSERVED_ORIGINAL_ACCEPTED"
				} else {
					s.State = "CANDIDATE_TRANSMITTED_ORIGINAL_ACCEPTED"
				}
			})
		} else {
			update(func(s *Status) {
				if s.State == "RUNNING_WAITING_FOR_VPN_PACKET" {
					s.State = "STOPPED_WITHOUT_MATCH"
				}
			})
		}
		update(func(s *Status) { s.Ended = time.Now().UTC() })
		return removeErr
	}
	// Once the first eligible packet has been processed, remove the interception
	// rule so the VPN can continue at line rate; the run remains inspectable.
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(25 * time.Millisecond):
				if processed.Load() {
					if err := removeRule(); err != nil {
						setCallbackError(err)
					}
					return
				}
			}
		}
	}()
	return status, stop, nil
}

func updateStatus(update func(func(*Status)), original, candidate []byte, transmitted bool) {
	update(func(status *Status) {
		status.PacketsSeen++
		if transmitted {
			status.CandidatesTransmitted++
		}
		status.OriginalSHA256 = sha256Hex(original)
		status.CandidateSHA256 = sha256Hex(candidate)
		if transmitted {
			status.State = "CANDIDATE_TRANSMITTED_ORIGINAL_PENDING_VERDICT"
		} else {
			status.State = "CONTROL_PACKET_OBSERVED"
		}
	})
}

func transmitRaw(raw []byte, mark uint32, iface string) error {
	if len(raw) < 20 {
		return fmt.Errorf("candidate packet is too short")
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
	if err != nil {
		return fmt.Errorf("open raw transport socket: %w", err)
	}
	defer unix.Close(fd)
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, int(mark)); err != nil {
		return fmt.Errorf("mark raw candidate: %w", err)
	}
	if iface == "" {
		return fmt.Errorf("selected egress interface is required for raw candidate transmission")
	}
	if err := unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface); err != nil {
		return fmt.Errorf("bind candidate to observed egress interface %s: %w", iface, err)
	}
	if err := unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
		return err
	}
	var addr [4]byte
	copy(addr[:], raw[16:20])
	return unix.Sendto(fd, raw, 0, &unix.SockaddrInet4{Addr: addr})
}

func nftInstall(table, target string, port int, queue uint16, mark uint32) error {
	conn := &nftables.Conn{}
	t := &nftables.Table{Name: table, Family: nftables.TableFamilyINet}
	conn.AddTable(t)
	policy := nftables.ChainPolicyAccept
	chain := conn.AddChain(&nftables.Chain{Name: "output", Table: t, Type: nftables.ChainTypeFilter, Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityFilter, Policy: &policy})
	addr := net.ParseIP(target).To4()
	if addr == nil {
		return fmt.Errorf("nftables target must be IPv4")
	}
	markBytes := make([]byte, 4)
	binary.NativeEndian.PutUint32(markBytes, mark)
	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, uint16(port))
	conn.AddRule(&nftables.Rule{Table: t, Chain: chain, Exprs: []expr.Any{
		&expr.Meta{Key: expr.MetaKeyMARK, Register: 1},
		&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: markBytes},
		&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.NFPROTO_IPV4}},
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: 16, Len: 4},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: addr},
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_TCP}},
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 2, Len: 2},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: portBytes},
		&expr.Queue{Num: queue, Flag: expr.QueueFlagBypass, Total: 1},
	}})
	if err := conn.Flush(); err != nil {
		return fmt.Errorf("install temporary scoped nftables rule: %w", err)
	}
	return nil
}

func nftRemove(table string) error {
	conn := &nftables.Conn{}
	tables, err := conn.ListTablesOfFamily(nftables.TableFamilyINet)
	if err != nil {
		return fmt.Errorf("list nftables tables: %w", err)
	}
	for _, existing := range tables {
		if existing.Name == table && existing.Family == nftables.TableFamilyINet {
			conn.DelTable(existing)
			if err := conn.Flush(); err != nil {
				return fmt.Errorf("remove temporary nftables table %s: %w", table, err)
			}
			return nil
		}
	}
	return nil
}

func randomUint16(max uint16) uint16 {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return uint16(randv2.IntN(int(max)))
	}
	return binary.BigEndian.Uint16(b[:]) % max
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum[:])
}
