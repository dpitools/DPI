package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"medodpi/internal/experiment"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

func observationName(id int) string {
	if id == 12 {
		return "Recent browser path comparison (observation only)"
	}
	return "TCP handshake and reset observation (observation only)"
}
func observationDescription(id int) string {
	if id == 12 {
		return "Observation only. Compare unchanged HTTPS connections with completed observations for this target and path in the last hour. No strategy is selected or applied."
	}
	return "Observation only. Count TCP handshakes, opening SYNs in both directions and resets on the selected connection. The proxy relays HTTPS unchanged. It cannot initiate a server-side simultaneous open or inject a reset."
}

type browserCounts struct {
	Connections, Handshakes, ClientSYN, PeerSYN, SYNACK, InboundResets, OutboundResets, BothOpened int
}
type browserComparison struct {
	Runs   int
	Totals browserCounts
}
type browserObservation struct {
	ObservationOnly                bool
	Scope, Target, PathKey, Detail string
	Current                        browserCounts
	PreviousHour                   *browserComparison `json:",omitempty"`
}

// Match only the outbound socket pairs recorded by this proxy. A capture on
// "any" can include other applications and the browser-to-proxy connection.
func observeBrowserFlow(summary *browserCounts, f *flow.Flow, packets []*packet.Packet) {
	if f.Handshake {
		summary.Handshakes++
	}
	var client, peer, closed bool
	for _, p := range packets {
		if p.FlowID != f.ID || p.HeaderLength == 0 {
			continue
		}
		local := fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort) == f.Client
		if strings.Contains(p.Flags, "R") {
			if local {
				summary.OutboundResets++
			} else {
				summary.InboundResets++
			}
			closed = true
			continue
		}
		if !strings.Contains(p.Flags, "S") {
			continue
		}
		if strings.Contains(p.Flags, "A") {
			summary.SYNACK++
			closed = true
			continue
		}
		if local {
			summary.ClientSYN++
			client = true
		} else {
			summary.PeerSYN++
			peer = true
		}
		if !closed && client && peer {
			summary.BothOpened++
			closed = true
		}
	}
}

// Compare only the same browser, destination authority, observed socket path
// and VPN identity. Exclude transient local ports and URL query parameters.
func browserPathKey(c *experiment.BrowserConfig, conn browserConnection) string {
	local, _, _ := net.SplitHostPort(conn.OutboundLocal)
	fields := []string{c.Browser, strings.ToLower(conn.Target), c.Mode, c.Interface, c.OutboundInterface, c.Provider, c.VPNSession, c.Proxy, local, conn.OutboundRemote}
	raw, _ := json.Marshal(fields)
	return experiment.BrowserInputHash(raw)
}

func (b *browserRun) browserObservation(ctx context.Context) (*browserObservation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(b.path.Connections) == 0 {
		return nil, fmt.Errorf("observation has no upstream socket")
	}
	first := b.path.Connections[0]
	obs := &browserObservation{ObservationOnly: true, Target: first.Target, PathKey: browserPathKey(b.c.Browser, first), Scope: "Client capture of the upstream TCP connection"}
	if b.c.Browser.Mode == "VPN_PROXY" {
		obs.Scope = "Local TCP connection to the VPN proxy. Remote handshakes and VPN egress are unverified."
	}
	pairs := make(map[[2]string]bool)
	for _, c := range b.path.Connections {
		if browserPathKey(b.c.Browser, c) != obs.PathKey {
			return nil, fmt.Errorf("the observed path changed during this session. Results cannot be grouped")
		}
		pairs[[2]string{flowEndpoint(c.OutboundLocal), flowEndpoint(c.OutboundRemote)}] = true
	}
	obs.Current.Connections = len(b.path.Connections)
	for _, f := range b.s.Capture.Flows() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pair := [2]string{f.Client, f.Server}
		if f.Transport != "TCP" || !pairs[pair] {
			continue
		}
		observeBrowserFlow(&obs.Current, f, b.s.Capture.FlowPackets(f.ID))
	}
	obs.Detail = fmt.Sprintf("Upstream connections %d. Observed TCP handshakes %d. Incoming resets %d. Outgoing resets %d. Flows with opening SYNs in both directions %d.", obs.Current.Connections, obs.Current.Handshakes, obs.Current.InboundResets, obs.Current.OutboundResets, obs.Current.BothOpened)
	if b.c.Method == 12 {
		prior := &browserComparison{}
		history, err := b.s.Store.RecentBrowserObservations(ctx, obs.PathKey, b.r.Started.Add(-time.Hour), b.r.Started)
		if err != nil {
			return nil, fmt.Errorf("read browser observation history: %w", err)
		}
		for _, raw := range history {
			var c browserCounts
			if json.Unmarshal(raw, &c) != nil || c.Connections < 1 {
				continue
			}
			prior.Runs++
			prior.Totals.Connections += c.Connections
			prior.Totals.Handshakes += c.Handshakes
			prior.Totals.InboundResets += c.InboundResets
			prior.Totals.OutboundResets += c.OutboundResets
			prior.Totals.SYNACK += c.SYNACK
			prior.Totals.ClientSYN += c.ClientSYN
			prior.Totals.PeerSYN += c.PeerSYN
			prior.Totals.BothOpened += c.BothOpened
		}
		obs.PreviousHour = prior
		if prior.Runs == 0 {
			obs.Detail += " No matching observations in the preceding hour."
		} else {
			obs.Detail += fmt.Sprintf(" Previous hour totals for this path include %d matching session(s), %d connection(s), %d handshake(s) and %d reset packet(s).", prior.Runs, prior.Totals.Connections, prior.Totals.Handshakes, prior.Totals.InboundResets+prior.Totals.OutboundResets)
		}
	}
	return obs, nil
}

func flowEndpoint(address string) string {
	return "[" + targetHost(address) + "]:" + targetPort(address)
}
