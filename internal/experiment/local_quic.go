package experiment

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"medodpi/internal/protocol/quicengine"
	"net"
	"sync"
	"time"

	quic "github.com/quic-go/quic-go"
)

// socketObservation preserves actual UDP payloads and socket addresses. These
// are socket observations, not fabricated Ethernet/IP packet captures.
type socketObservation struct {
	Time                time.Time
	Source, Destination string
	Payload             []byte
}
type tracedUDP struct {
	net.PacketConn
	mu           sync.Mutex
	observations []socketObservation
	bytes        int
	truncated    bool
}

func (s *tracedUDP) record(b []byte, source, destination net.Addr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.observations) >= 512 || s.bytes+len(b) > 2<<20 {
		s.truncated = true
		return
	}
	s.observations = append(s.observations, socketObservation{time.Now().UTC(), source.String(), destination.String(), append([]byte(nil), b...)})
	s.bytes += len(b)
}
func (s *tracedUDP) ReadFrom(b []byte) (int, net.Addr, error) {
	n, peer, err := s.PacketConn.ReadFrom(b)
	if n > 0 && peer != nil {
		s.record(b[:n], peer, s.LocalAddr())
	}
	return n, peer, err
}
func (s *tracedUDP) WriteTo(b []byte, peer net.Addr) (int, error) {
	n, err := s.PacketConn.WriteTo(b, peer)
	if n > 0 {
		s.record(b[:n], s.LocalAddr(), peer)
	}
	return n, err
}
func (s *tracedUDP) snapshot() ([]socketObservation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]socketObservation(nil), s.observations...), s.truncated
}
func newTracedUDP() (*tracedUDP, error) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return &tracedUDP{PacketConn: conn}, nil
}

type recordedCIDs struct {
	mu  sync.Mutex
	ids []string
}

func (g *recordedCIDs) ConnectionIDLen() int { return 8 }
func (g *recordedCIDs) GenerateConnectionID() (quic.ConnectionID, error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return quic.ConnectionID{}, err
	}
	g.mu.Lock()
	g.ids = append(g.ids, hex.EncodeToString(id[:]))
	g.mu.Unlock()
	return quic.ConnectionIDFromBytes(id[:]), nil
}
func (g *recordedCIDs) snapshot() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.ids...)
}

type localMigrationAdapter struct {
	lifecycle          Config
	listener           *quic.Listener
	initial, alternate *quic.Transport
	clientTLS          *tls.Config
	ids                *recordedCIDs
}

func (a *localMigrationAdapter) Capability() quicengine.TransportCapability {
	return quicengine.MigrationCapability()
}
func localQUICConfig() *quic.Config {
	return &quic.Config{Versions: []quic.Version{quic.Version1}, HandshakeIdleTimeout: 3 * time.Second, MaxIdleTimeout: 10 * time.Second, MaxIncomingStreams: 2, MaxIncomingUniStreams: -1, MaxStreamReceiveWindow: 65536, MaxConnectionReceiveWindow: 131072, DisablePathMTUDiscovery: true}
}

// RunMigration uses one authenticated connection and one bidirectional stream
// before and after a real PATH_CHALLENGE/PATH_RESPONSE and source-port change.
func (a *localMigrationAdapter) RunMigration(ctx context.Context, c quicengine.MigrationConfig) (quicengine.MigrationResult, error) {
	r := quicengine.MigrationResult{Evidence: "Disposable loopback QUICv1/TLS1.3 endpoint using quic-go v0.62.0. One connection and one application stream are retained across path validation and switching. ConnectionIDs are actually generated local IDs, not a claim that every ID was selected. Application round-trip duration is not transport smoothed RTT. No censorship path or field effectiveness is measured."}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type serverObservation struct {
		peer string
		err  error
	}
	serverObservations := make(chan serverObservation, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		server, err := a.listener.Accept(ctx)
		if err != nil {
			serverObservations <- serverObservation{err: err}
			return
		}
		defer server.CloseWithError(0, "")
		stop := context.AfterFunc(ctx, func() { _ = server.CloseWithError(0, "cancelled") })
		defer stop()
		stream, err := server.AcceptStream(ctx)
		if err != nil {
			serverObservations <- serverObservation{err: err}
			return
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = stream.SetDeadline(deadline)
		}
		for i := 0; i < 2; i++ {
			request := make([]byte, len(localRequest))
			if _, err = io.ReadFull(stream, request); err != nil {
				serverObservations <- serverObservation{err: err}
				return
			}
			if string(request) != localRequest {
				serverObservations <- serverObservation{err: fmt.Errorf("unexpected application request")}
				return
			}
			if _, err = io.WriteString(stream, localResponse); err != nil {
				serverObservations <- serverObservation{err: err}
				return
			}
			// The peer path is committed asynchronously after its validation
			// packets are processed. Application bytes can arrive before that
			// state update; wait for observed transport state, not an assumed
			// immediate RemoteAddr change at the moment ReadFull returns.
			if i == 1 {
				ticker := time.NewTicker(time.Millisecond)
				for server.RemoteAddr().String() != c.NewLocalAddress {
					select {
					case <-ctx.Done():
						ticker.Stop()
						serverObservations <- serverObservation{err: ctx.Err()}
						return
					case <-ticker.C:
					}
				}
				ticker.Stop()
			}
			peer := server.RemoteAddr().String()
			serverObservations <- serverObservation{peer: peer}
		}
		// Keep the same stream/connection alive until the client verified data.
		<-ctx.Done()
	}()
	defer func() { cancel(); <-done }()
	conn, err := a.initial.Dial(ctx, a.listener.Addr(), a.clientTLS, localQUICConfig())
	if err != nil {
		return r, err
	}
	defer conn.CloseWithError(0, "")
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseWithError(0, "cancelled") })
	defer stop()
	r.EndpointHandshakeCompleted = conn.ConnectionState().TLS.HandshakeComplete
	stream, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return r, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = stream.SetDeadline(deadline)
	}
	probe := func() (string, time.Duration, string, error) {
		start := time.Now()
		if _, err := io.WriteString(stream, localRequest); err != nil {
			return "", 0, "", err
		}
		response := make([]byte, len(localResponse))
		if _, err := io.ReadFull(stream, response); err != nil {
			return "", 0, "", err
		}
		select {
		case observed := <-serverObservations:
			return hashBytes(response), time.Since(start), observed.peer, observed.err
		case <-ctx.Done():
			return "", 0, "", ctx.Err()
		}
	}
	before, elapsed, oldPeer, err := probe()
	if err != nil {
		return r, err
	}
	r.BeforeSHA256 = before
	r.ApplicationRoundTripBeforeMS = float64(elapsed.Microseconds()) / 1000
	r.Events = append(r.Events, quicengine.PathEvent{Kind: "TLS_HANDSHAKE_AND_BASELINE", Validation: "ENDPOINT_VALIDATED", LocalAddress: c.InitialLocalAddress, PeerAddress: c.ServerAddress, Time: time.Now().UTC(), Evidence: "Pinned disposable certificate verified; expected application response received on the original path."})
	baseline := &EndpointObservation{Address: c.ServerAddress, ApplicationSucceeded: before == c.ExpectedApplicationSHA256, ProtocolAccepted: r.EndpointHandshakeCompleted, Outcome: "APPLICATION_REQUEST_SUCCEEDED"}
	if err := a.lifecycle.beginCandidate(ctx, baseline, c.ServerAddress, "udp"); err != nil {
		return r, err
	}
	path, err := conn.AddPath(a.alternate)
	if err != nil {
		return r, err
	}
	if err = path.Probe(ctx); err != nil {
		return r, fmt.Errorf("QUIC path validation: %w", err)
	}
	r.PathValidated = true
	if err = path.Switch(); err != nil {
		return r, fmt.Errorf("QUIC path switch: %w", err)
	}
	after, elapsed, newPeer, err := probe()
	if err != nil {
		return r, err
	}
	r.AfterSHA256 = after
	r.ApplicationRoundTripAfterMS = float64(elapsed.Microseconds()) / 1000
	r.ConnectionContinuous = conn.Context().Err() == nil && oldPeer == c.InitialLocalAddress && newPeer == c.NewLocalAddress && oldPeer != newPeer && conn.LocalAddr().String() == c.NewLocalAddress
	r.ApplicationContinuous = before == c.ExpectedApplicationSHA256 && after == c.ExpectedApplicationSHA256
	r.ConnectionIDs = a.ids.snapshot()
	r.Events = append(r.Events, quicengine.PathEvent{Kind: "TRANSPORT_PATH_VALIDATION_OBSERVED", Validation: "VALIDATED_BY_ADAPTER", PreviousLocal: oldPeer, LocalAddress: newPeer, PeerAddress: c.ServerAddress, Time: time.Now().UTC(), Evidence: "quic-go Path.Probe and Path.Switch succeeded; the same server connection and stream observed the new peer port and returned the expected response."})
	return r, nil
}

func runDisposableMigration(ctx context.Context, configs ...Config) (quicengine.MigrationResult, []socketObservation, bool, error) {
	if err := ctx.Err(); err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	cert, roots, err := disposableCertificate()
	if err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	serverSocket, err := newTracedUDP()
	if err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	defer serverSocket.Close()
	initialSocket, err := newTracedUDP()
	if err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	defer initialSocket.Close()
	alternateSocket, err := newTracedUDP()
	if err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	defer alternateSocket.Close()
	ids := &recordedCIDs{}
	server := &quic.Transport{Conn: serverSocket, ConnectionIDGenerator: ids}
	defer server.Close()
	initial := &quic.Transport{Conn: initialSocket, ConnectionIDGenerator: ids}
	defer initial.Close()
	alternate := &quic.Transport{Conn: alternateSocket, ConnectionIDGenerator: ids}
	defer alternate.Close()
	tlsServer := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{"medodpi-migration"}}
	listener, err := server.Listen(tlsServer, localQUICConfig())
	if err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	defer listener.Close()
	liveConfig := Config{}
	if len(configs) > 0 {
		liveConfig = configs[0]
	}
	if err := liveConfig.beginBaseline(ctx, listener.Addr().String(), "udp"); err != nil {
		return quicengine.MigrationResult{}, nil, false, err
	}
	adapter := &localMigrationAdapter{lifecycle: liveConfig, listener: listener, initial: initial, alternate: alternate, ids: ids, clientTLS: &tls.Config{RootCAs: roots, ServerName: "example.test", MinVersion: tls.VersionTLS13, NextProtos: []string{"medodpi-migration"}}}
	config := quicengine.MigrationConfig{ServerAddress: listener.Addr().String(), InitialLocalAddress: initialSocket.LocalAddr().String(), NewLocalAddress: alternateSocket.LocalAddr().String(), Timeout: 15 * time.Second, ExpectedApplicationSHA256: hashBytes([]byte(localResponse))}
	r, err := quicengine.RunMigration(ctx, config, adapter)
	// Observe only client sockets to avoid duplicating datagrams on both ends.
	one, truncated1 := initialSocket.snapshot()
	two, truncated2 := alternateSocket.snapshot()
	return r, append(one, two...), truncated1 || truncated2, err
}
