package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"medodpi/internal/experiment"
)

// DefaultBrowserDOHPresets lists verified IPv4-reachable DNS-over-HTTPS
// endpoints (IP-literal endpoints first so they work even when system DNS is
// poisoned with RFC1918 sinkhole answers such as 10.10.34.35).
var DefaultBrowserDOHPresets = []string{
	"https://94.140.15.16/dns-query",
	"https://94.140.15.15/dns-query",
	"https://94.140.14.14/dns-query",
	"https://185.222.222.222/dns-query",
	"https://doh.sb/dns-query",
	"https://dns.artikel10.org/dns-query",
	"https://dns.kernel-error.de/dns-query",
	"https://adfreedns.top/dns-query",
	"https://dnsbunker.org/dns-query",
	"https://cubedns.com/dns-query",
	"https://1.1.1.1/dns-query",
}

type dohCacheEntry struct {
	ips     []net.IPAddr
	expires time.Time
}

var (
	dohCacheMu    sync.Mutex
	dohCache      = map[string]dohCacheEntry{}
	dohPreferred  = map[string]string{}
)

// Browser policy stays here so experiment and offline IPv6 adapters keep their
// existing behavior. Check again at the socket boundary as well as in preflight.
func browserIPv4Policy(c experiment.Config) error {
	if c.Method == 49 || c.Method == 57 && c.Variant == 1 || c.Method == 50 && c.Variant == 1 || c.TCPResearch != nil && c.TCPResearch.IPVersion == 6 {
		return fmt.Errorf("Live browser connections use IPv4 only. This IPv6 method or IPVersion setting is unavailable.")
	}
	return nil
}

func validBrowserDOHURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "auto") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("DoH resolver must be an https:// URL without credentials or a fragment")
	}
	if strings.Contains(u.Hostname(), ":") || strings.HasPrefix(u.Hostname(), "[") {
		return fmt.Errorf("DoH resolver must use an IPv4 address or hostname")
	}
	return nil
}

func lookupBrowserIPv4(ctx context.Context, host string) ([]net.IPAddr, error) {
	return lookupBrowserIPv4WithOptions(ctx, host, "", "")
}

func lookupBrowserIPv4WithOptions(ctx context.Context, host, dohURL, outboundIface string) ([]net.IPAddr, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host = strings.TrimSpace(host)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			return []net.IPAddr{{IP: ip4}}, nil
		}
		return nil, fmt.Errorf("no IPv4 address found for %s", host)
	}
	dohURL = strings.TrimSpace(dohURL)
	if dohURL != "" && !strings.EqualFold(dohURL, "auto") {
		ips, err := lookupBrowserIPv4DOH(ctx, host, dohURL, outboundIface)
		if err != nil {
			return nil, fmt.Errorf("DoH lookup via %s failed: %w", dohURL, err)
		}
		return ips, nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	addresses := make([]net.IPAddr, 0, len(ips))
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			addresses = append(addresses, net.IPAddr{IP: ip4})
		}
	}
	if strings.EqualFold(dohURL, "auto") && isPublicDNSHostname(host) {
		if err == nil && len(browserIPv4Addresses(addresses, true)) > 0 {
			return addresses, nil
		}
		if dohIPs, dohErr := lookupBrowserIPv4AutoDOH(ctx, host, outboundIface); dohErr == nil && len(dohIPs) > 0 {
			return dohIPs, nil
		}
	}
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("no IPv4 address found for %s", host)
	}
	return addresses, nil
}

func isPublicDNSHostname(host string) bool {
	lower := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if !strings.Contains(lower, ".") || net.ParseIP(lower) != nil {
		return false
	}
	for _, suffix := range []string{".localhost", ".test", ".local", ".internal", ".home.arpa", ".example"} {
		if strings.HasSuffix(lower, suffix) {
			return false
		}
	}
	return true
}

func lookupBrowserIPv4AutoDOH(ctx context.Context, host, outboundIface string) ([]net.IPAddr, error) {
	var lastErr error
	candidates := make([]string, 0, len(DefaultBrowserDOHPresets)+1)
	dohCacheMu.Lock()
	preferred := dohPreferred[outboundIface]
	dohCacheMu.Unlock()
	if preferred != "" {
		candidates = append(candidates, preferred)
	}
	for _, preset := range DefaultBrowserDOHPresets {
		if preset == preferred {
			continue
		}
		candidates = append(candidates, preset)
	}
	for _, preset := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		u, err := url.Parse(preset)
		if err != nil || u.Hostname() == "" {
			continue
		}
		if net.ParseIP(u.Hostname()) == nil && strings.EqualFold(u.Hostname(), host) {
			continue
		}
		attemptCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ips, lookupErr := lookupBrowserIPv4DOH(attemptCtx, host, preset, outboundIface)
		cancel()
		if lookupErr == nil && len(browserIPv4Addresses(ips, true)) > 0 {
			dohCacheMu.Lock()
			dohPreferred[outboundIface] = preset
			dohCacheMu.Unlock()
			return ips, nil
		}
		lastErr = lookupErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("auto DoH fallback found no public IPv4 address for %s", host)
}

func lookupBrowserIPv4DOH(ctx context.Context, host, dohURL, outboundIface string) ([]net.IPAddr, error) {
	if err := validBrowserDOHURL(dohURL); err != nil {
		return nil, err
	}
	fqdn := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".") + "."
	cacheKey := dohURL + "|" + outboundIface + "|" + fqdn
	now := time.Now()
	dohCacheMu.Lock()
	if entry, ok := dohCache[cacheKey]; ok && now.Before(entry.expires) && len(entry.ips) > 0 {
		cached := append([]net.IPAddr(nil), entry.ips...)
		dohCacheMu.Unlock()
		return cached, nil
	}
	dohCacheMu.Unlock()

	name, err := dnsmessage.NewName(fqdn)
	if err != nil {
		return nil, fmt.Errorf("invalid DNS hostname %q: %w", host, err)
	}
	query := dnsmessage.Message{
		Header: dnsmessage.Header{ID: 0, RecursionDesired: true},
		Questions: []dnsmessage.Question{{
			Name:  name,
			Type:  dnsmessage.TypeA,
			Class: dnsmessage.ClassINET,
		}},
	}
	wire, err := query.Pack()
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if outboundIface != "" && outboundIface != "any" && outboundIface != "lo" {
		if err := bindBrowserInterface(dialer, outboundIface); err != nil {
			return nil, err
		}
	}
	transport := &http.Transport{
		DialContext: func(dialCtx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(dialCtx, "tcp4", addr)
		},
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, dohURL, bytes.NewReader(wire))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/dns-message")
	request.Header.Set("Accept", "application/dns-message")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 65536))
	if err != nil {
		return nil, err
	}
	var parsed dnsmessage.Message
	if err := parsed.Unpack(body); err != nil {
		return nil, fmt.Errorf("invalid DNS message: %w", err)
	}
	if parsed.RCode != dnsmessage.RCodeSuccess {
		return nil, fmt.Errorf("DNS response code %v", parsed.RCode)
	}
	addresses := make([]net.IPAddr, 0, len(parsed.Answers))
	minTTL := uint32(60)
	for _, answer := range parsed.Answers {
		if answer.Header.Type != dnsmessage.TypeA {
			continue
		}
		record, ok := answer.Body.(*dnsmessage.AResource)
		if !ok {
			continue
		}
		ip := net.IPv4(record.A[0], record.A[1], record.A[2], record.A[3]).To4()
		if ip != nil {
			addresses = append(addresses, net.IPAddr{IP: ip})
			if answer.Header.TTL > 0 && answer.Header.TTL < minTTL {
				minTTL = answer.Header.TTL
			}
		}
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("no IPv4 A record returned for %s", host)
	}
	ttl := time.Duration(minTTL) * time.Second
	if ttl < 10*time.Second {
		ttl = 10 * time.Second
	}
	if ttl > 2*time.Minute {
		ttl = 2 * time.Minute
	}
	dohCacheMu.Lock()
	if len(dohCache) > 512 {
		dohCache = map[string]dohCacheEntry{}
	}
	dohCache[cacheKey] = dohCacheEntry{ips: append([]net.IPAddr(nil), addresses...), expires: time.Now().Add(ttl)}
	dohCacheMu.Unlock()
	return addresses, nil
}

func browserIPv4Addresses(ips []net.IPAddr, publicOnly bool) []string {
	addresses := make([]string, 0, len(ips))
	seen := make(map[string]bool, len(ips))
	for _, addr := range ips {
		ip := addr.IP.To4()
		if ip == nil || addr.Zone != "" {
			continue
		}
		if publicOnly && (!ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
			continue
		}
		address := ip.String()
		if !seen[address] {
			addresses = append(addresses, address)
			seen[address] = true
		}
	}
	return addresses
}

func browserIPv4Unavailable(host string, ips []net.IPAddr) error {
	return fmt.Errorf("MedoDPI's resolver returned %v for %s. This website needs a public IPv4 address. No upstream connection was made. Configure a DoH resolver (for example https://1.1.1.1/dns-query or https://dns.artikel10.org/dns-query) if your ISP poisons DNS", browserIPv4Addresses(ips, false), host)
}

func publicBrowserAddresses(ctx context.Context, host, port string) ([]string, error) {
	return publicBrowserAddressesWithOptions(ctx, host, port, "", "")
}

func publicBrowserAddressesWithOptions(ctx context.Context, host, port, dohURL, outboundIface string) ([]string, error) {
	ips, err := lookupBrowserIPv4WithOptions(ctx, host, dohURL, outboundIface)
	if err != nil {
		return nil, fmt.Errorf("page resource destination is not a verified public IPv4 address: %w", err)
	}
	addresses := browserIPv4Addresses(ips, true)
	if len(addresses) == 0 {
		return nil, browserIPv4Unavailable(host, ips)
	}
	for i, address := range addresses {
		// Keep the checked numeric addresses, never a hostname that a later dial
		// or proxy could resolve to an unchecked private address or IPv6 peer.
		addresses[i] = net.JoinHostPort(address, port)
	}
	return addresses, nil
}

func publicBrowserAddress(ctx context.Context, host, port string) (string, error) {
	addresses, err := publicBrowserAddresses(ctx, host, port)
	if err != nil {
		return "", err
	}
	return addresses[0], nil
}

type browserDialContext func(context.Context, string, string) (net.Conn, error)

func browserIPv4Network(network string) (string, error) {
	switch network {
	case "tcp", "tcp4":
		return "tcp4", nil
	case "udp", "udp4":
		return "udp4", nil
	default:
		return "", fmt.Errorf("live browser traffic is IPv4-only; socket network %q is unavailable", network)
	}
}

// Retry only the checked addresses from one DNS response. The caller retains a
// single overall timeout, interface binding and any TCP interceptor controls.
func dialBrowserIPv4(ctx context.Context, network string, addresses []string, dial browserDialContext, checkRoute func(string) error) (net.Conn, error) {
	network, err := browserIPv4Network(network)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("browser destination has no usable IPv4 address")
	}
	for _, address := range addresses {
		host, _, err := net.SplitHostPort(address)
		if err != nil || net.ParseIP(host).To4() == nil {
			return nil, fmt.Errorf("live browser traffic requires a pinned IPv4 destination: %q", address)
		}
	}
	var failures []error
	for _, address := range addresses {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if checkRoute != nil {
			host, _, _ := net.SplitHostPort(address)
			if err := checkRoute(host); err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", address, err))
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		conn, err := dial(ctx, network, address)
		if ctx.Err() != nil {
			if conn != nil {
				_ = conn.Close()
			}
			return nil, ctx.Err()
		}
		if err == nil {
			return conn, nil
		}
		if conn != nil {
			_ = conn.Close()
		}
		failures = append(failures, fmt.Errorf("%s: %w", address, err))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, errors.Join(failures...)
}
