package server

import (
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/experiment"
	"net"
	"net/url"
	"strings"
)

func browserMethodScheme(id int) string {
	if experiment.BrowserHTTPMethod(id) {
		return "http"
	}
	return "https"
}
func browserDefaultPort(scheme string) string {
	if scheme == "http" {
		return "80"
	}
	return "443"
}
func browserDestinationIP(c experiment.Config, ips []net.IPAddr) (string, error) {
	if err := browserIPv4Policy(c); err != nil {
		return "", err
	}
	// Preserve explicitly named lab endpoints. A public hostname resolving to
	// a private sink address is not permission to send it test traffic.
	if c.Browser != nil && c.Browser.URL != "" {
		u, err := url.Parse(c.Browser.URL)
		if err != nil || u.Hostname() == "" {
			return "", fmt.Errorf("invalid browser target")
		}
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		local := !strings.Contains(host, ".") || net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".home.arpa")
		if !local {
			addresses := browserIPv4Addresses(ips, true)
			if len(addresses) == 0 {
				return "", browserIPv4Unavailable(host, ips)
			}
			return addresses[0], nil
		}
	}
	addresses := browserIPv4Addresses(ips, false)
	if len(addresses) == 0 {
		return "", fmt.Errorf("live browser target has no usable IPv4 address")
	}
	return addresses[0], nil
}
func (b *browserRun) tcpReportsLocked() any {
	if b.tcpInterceptor == nil {
		return nil
	}
	reports, errs := b.tcpInterceptor.Snapshot()
	return map[string]any{"Connections": reports, "Errors": errs}
}

// A diagnostic handshake can fail before Dial returns a connected socket.
// Retain the captured receiver operation instead of discarding it as a dial
// error. Successful browsing is assessed independently by browser telemetry.
func (b *browserRun) receiverHandshakeFailed(target, browser, processing string, dialErr error) bool {
	if b.tcpInterceptor == nil {
		return false
	}
	isReceiver := experiment.BrowserTCPReceiverMethod(b.c.Method)
	isPreHandshake := b.c.Method == 8 || b.c.Method == 11 || b.c.Method == 21
	if !isReceiver && !isPreHandshake {
		return false
	}
	reports, errs := b.tcpInterceptor.Snapshot()
	if len(errs) != 0 {
		return false
	}
	for _, report := range reports {
		if len(report.Errors) > 0 || !strings.EqualFold(targetPort(report.Server), targetPort(target)) {
			continue
		}
		if b.directIP != "" && targetHost(report.Server) != b.directIP {
			continue
		}
		if isReceiver {
			if report.InboundVerdictsApplied == 0 {
				continue
			}
			b.mu.Lock()
			b.path.Connections = append(b.path.Connections, browserConnection{Target: target, Browser: browser, Processing: processing, OutboundLocal: report.Client, OutboundRemote: report.Server})
			b.processingOK = false
			b.mu.Unlock()
			b.connectionError(fmt.Errorf("receiver operation executed; upstream handshake rejected: %w", dialErr))
			b.stage(4, "COMPLETED", "Receiver handshake operation delivered locally; the upstream connection did not complete")
			return true
		}
		if report.PacketsTransmitted == 0 || len(report.Observations) == 0 {
			continue
		}
		b.mu.Lock()
		b.path.Connections = append(b.path.Connections, browserConnection{Target: target, Browser: browser, Processing: processing, OutboundLocal: report.Client, OutboundRemote: report.Server})
		b.processingOK = false
		b.mu.Unlock()
		b.connectionError(fmt.Errorf("diagnostic handshake operation transmitted; upstream handshake did not complete: %w", dialErr))
		b.stage(4, "COMPLETED", "Diagnostic handshake packet transmitted; the upstream connection did not complete")
		return true
	}
	return false
}

// Verify packet operations from IP packets, preserving fragment and overlap evidence.
func (b *browserRun) tcpResultHasCandidate() bool {
	if b.tcpInterceptor == nil {
		return false
	}
	reports, errs := b.tcpInterceptor.Snapshot()
	if len(reports) == 0 || len(errs) > 0 {
		return false
	}
	observed := map[string]bool{}
	checksumNormalized := map[string]bool{}
	for off := 0; ; off += 2000 {
		rows, count, err := b.s.Capture.Packets("", 0, off, 2000)
		if err != nil {
			return false
		}
		for _, p := range rows {
			if p.Truncated {
				continue
			}
			decoded := gopacket.NewPacket(p.Raw, layers.LinkType(p.LinkType), gopacket.Default)
			if network := decoded.NetworkLayer(); network != nil {
				raw := append(append([]byte{}, network.LayerContents()...), network.LayerPayload()...)
				observed[experiment.BrowserInputHash(raw)] = true
				if hash := experiment.BrowserTCPReceiverPacketHash(raw); hash != "" {
					checksumNormalized[hash] = true
				}
			}
		}
		if off+len(rows) >= count || len(rows) == 0 {
			break
		}
	}
	operations := 0
	for _, report := range reports {
		if len(report.Errors) > 0 {
			return false
		}
		for _, o := range report.Observations {
			operations++
			if experiment.BrowserTCPReceiverMethod(b.c.Method) && o.Direction == "inbound" {
				// AF_PACKET observes ingress before LOCAL_IN modification. A
				// successful queue verdict proves local submission, not that
				// altered bytes were received from the remote endpoint.
				inputObserved := observed[o.OriginalSHA256] || o.OriginalChecksumNormalizedSHA256 != "" && checksumNormalized[o.OriginalChecksumNormalizedSHA256]
				if !inputObserved || report.InboundVerdictsApplied == 0 {
					return false
				}
				if len(o.CandidateSHA256) > 0 && report.PacketsReplacedLocally != 1 {
					return false
				}
				if len(o.CandidateSHA256) > 1 && report.PacketsInjectedLocally != len(o.CandidateSHA256)-1 {
					return false
				}
				continue
			}
			// Input capture precedes a queue verdict: suppression is only a local decision.
			origSeen := observed[o.OriginalSHA256] || (o.OriginalChecksumNormalizedSHA256 != "" && checksumNormalized[o.OriginalChecksumNormalizedSHA256])
			if o.Dropped {
				if !origSeen {
					return false
				}
				continue
			}
			if len(o.CandidateSHA256) == 0 {
				if !origSeen {
					return false
				}
			}
			for idx, hash := range o.CandidateSHA256 {
				normHash := ""
				if idx < len(o.CandidateChecksumNormalizedSHA256) {
					normHash = o.CandidateChecksumNormalizedSHA256[idx]
				}
				if !observed[hash] && (normHash == "" || !checksumNormalized[normHash]) {
					return false
				}
			}
		}
	}
	return operations > 0
}
