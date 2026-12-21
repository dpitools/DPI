package vpn

import (
	"net"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type Proxy struct {
	Endpoint, Provider, Protocol, Evidence string
	PID                                    int
}

func Proxies() []Proxy {
	out := []Proxy{}
	known := map[int]string{}
	for _, p := range processes() {
		known[p.PID] = p.Provider
	}
	if runtime.GOOS == "windows" {
		b, e := run("netstat", "-ano", "-p", "tcp")
		if e != nil {
			return out
		}
		for _, line := range strings.Split(string(b), "\n") {
			v := strings.Fields(line)
			if len(v) < 5 || v[0] != "TCP" || v[3] != "LISTENING" {
				continue
			}
			pid, _ := strconv.Atoi(v[4])
			provider, ok := known[pid]
			if !ok {
				continue
			}
			host, _, e := net.SplitHostPort(v[1])
			if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
				continue
			}
			out = append(out, Proxy{Endpoint: v[1], Provider: provider, PID: pid, Protocol: "UNKNOWN", Evidence: "Loopback listening socket owned by an observed VPN/proxy core; SOCKS vs HTTP not inferred from port"})
		}
		return out
	}
	if runtime.GOOS == "linux" {
		if output, err := run("ss", "-H", "-lntp"); err == nil {
			out = append(out, parseLinuxProxyListeners(string(output), known)...)
		}
	}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		if value := os.Getenv(key); value != "" {
			u, e := url.Parse(value)
			if e == nil && u.Host != "" {
				out = append(out, Proxy{Endpoint: u.Host, Protocol: u.Scheme, Provider: "environment", Evidence: key + " configured; credentials redacted; application usage not established"})
			}
		}
	}
	return out
}

var listenerPID = regexp.MustCompile(`pid=([0-9]+)`)

func parseLinuxProxyListeners(output string, known map[int]string) []Proxy {
	out := []Proxy{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		host, port, err := net.SplitHostPort(fields[3])
		if err != nil {
			continue
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			continue
		}
		if n, e := strconv.Atoi(port); e != nil || n < 1 || n > 65535 {
			continue
		}
		for _, match := range listenerPID.FindAllStringSubmatch(line, -1) {
			pid, _ := strconv.Atoi(match[1])
			provider, ok := known[pid]
			if !ok {
				continue
			}
			out = append(out, Proxy{Endpoint: fields[3], Provider: provider, PID: pid, Protocol: "UNKNOWN", Evidence: "Linux ss loopback TCP listener owned by an observed VPN core. Protocol and browser/VPN egress remain unverified."})
			break
		}
	}
	return out
}
