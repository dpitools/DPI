package quicengine

import (
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"
)

type PathObservation struct {
	DestinationCID, SourceCID, LocalAddress, PeerAddress string
	Time                                                 time.Time
	// VerifiedByTransport may be set only by a real cooperating transport
	// adapter that observed PATH_CHALLENGE/PATH_RESPONSE and stream continuity.
	VerifiedByTransport bool
	RTT                 *time.Duration
	ApplicationHash     string
}
type PathEvent struct {
	ConnectionID, PreviousLocal, PreviousPeer, LocalAddress, PeerAddress string
	Time                                                                 time.Time
	Kind, Validation, Evidence                                           string
	RTTNanoseconds                                                       *int64
}
type Connection struct {
	ID                        string
	CIDs                      []string
	Events                    []PathEvent
	FirstSeen, LastSeen       time.Time
	LocalAddress, PeerAddress string
	PathValidated             bool
	ApplicationHash           string
}
type Tracker struct {
	mu          sync.Mutex
	connections map[string]*Connection
	aliases     map[string]string
	limit       int
}

func NewTracker() *Tracker {
	return &Tracker{connections: map[string]*Connection{}, aliases: map[string]string{}, limit: 256}
}
func validCID(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) > 0 && len(b) <= 20
}

// Observe tracks CID/path evidence without inventing endpoint validation from
// an address change. QUIC has a separate connection tracker because its state
// and encrypted paths are independent of TCP sequence numbers.
func (t *Tracker) Observe(o PathObservation) (Connection, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !validCID(o.DestinationCID) {
		return Connection{}, fmt.Errorf("a nonempty valid observed QUIC connection ID is required")
	}
	if o.Time.IsZero() {
		return Connection{}, fmt.Errorf("observation timestamp is required")
	}
	if o.LocalAddress == "" || o.PeerAddress == "" {
		return Connection{}, fmt.Errorf("both path addresses are required")
	}
	id := t.aliases[o.DestinationCID]
	c := t.connections[id]
	if c == nil {
		if len(t.connections) >= t.limit {
			var oldest *Connection
			for _, v := range t.connections {
				if oldest == nil || v.LastSeen.Before(oldest.LastSeen) {
					oldest = v
				}
			}
			if oldest != nil {
				delete(t.connections, oldest.ID)
				for _, cid := range oldest.CIDs {
					delete(t.aliases, cid)
				}
			}
		}
		c = &Connection{ID: o.DestinationCID, CIDs: []string{o.DestinationCID}, Events: []PathEvent{}, FirstSeen: o.Time, LastSeen: o.Time, LocalAddress: o.LocalAddress, PeerAddress: o.PeerAddress}
		t.connections[c.ID] = c
		t.aliases[o.DestinationCID] = c.ID
		c.Events = append(c.Events, PathEvent{ConnectionID: c.ID, LocalAddress: o.LocalAddress, PeerAddress: o.PeerAddress, Time: o.Time, Kind: "CONNECTION_ID_OBSERVED", Validation: "UNKNOWN", Evidence: "Visible connection-ID association only; no endpoint handshake or peer identity established"})
	} else if o.Time.Before(c.LastSeen) {
		return copyConnection(c), nil
	}
	if o.SourceCID != "" && validCID(o.SourceCID) && o.VerifiedByTransport {
		if existing := t.aliases[o.SourceCID]; existing != "" && existing != c.ID {
			return Connection{}, fmt.Errorf("connection-ID alias already belongs to another observed connection")
		}
		if t.aliases[o.SourceCID] == "" && len(c.CIDs) < 16 {
			c.CIDs = append(c.CIDs, o.SourceCID)
			t.aliases[o.SourceCID] = c.ID
		}
	}
	changed := c.LocalAddress != o.LocalAddress || c.PeerAddress != o.PeerAddress
	if changed || o.VerifiedByTransport {
		event := PathEvent{ConnectionID: c.ID, PreviousLocal: c.LocalAddress, PreviousPeer: c.PeerAddress, LocalAddress: o.LocalAddress, PeerAddress: o.PeerAddress, Time: o.Time, Kind: "PATH_CHANGE_CANDIDATE", Validation: "UNVALIDATED", Evidence: "Peer/local address changed for a visible CID. NAT rebinding, CID collision, spoofed packets and capture changes remain possible; successful QUIC migration is not established."}
		if o.VerifiedByTransport {
			event.Kind = "TRANSPORT_PATH_VALIDATION_OBSERVED"
			event.Validation = "VALIDATED_BY_ADAPTER"
			event.Evidence = "Cooperating transport adapter reported path validation; inspect its endpoint and application-continuity evidence"
			c.PathValidated = true
		}
		if o.RTT != nil && *o.RTT >= 0 {
			n := o.RTT.Nanoseconds()
			event.RTTNanoseconds = &n
		}
		c.Events = append(c.Events, event)
		if len(c.Events) > 256 {
			c.Events = append([]PathEvent(nil), c.Events[len(c.Events)-256:]...)
		}
	}
	if changed && !o.VerifiedByTransport {
		c.PathValidated = false
	}
	c.LocalAddress = o.LocalAddress
	c.PeerAddress = o.PeerAddress
	c.LastSeen = o.Time
	if o.VerifiedByTransport {
		c.ApplicationHash = o.ApplicationHash
	}
	return copyConnection(c), nil
}
func copyConnection(c *Connection) Connection {
	out := *c
	out.CIDs = append([]string{}, c.CIDs...)
	out.Events = append([]PathEvent{}, c.Events...)
	for i := range out.Events {
		if out.Events[i].RTTNanoseconds != nil {
			n := *out.Events[i].RTTNanoseconds
			out.Events[i].RTTNanoseconds = &n
		}
	}
	return out
}
func (t *Tracker) Connections() []Connection {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []Connection{}
	for _, c := range t.connections {
		out = append(out, copyConnection(c))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].ID < out[j].ID
		}
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	return out
}
