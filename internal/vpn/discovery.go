package vpn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"medodpi/internal/platform"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func jsonRows(b []byte, target any) error {
	b = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(b), []byte{0xef, 0xbb, 0xbf}))
	if len(b) > 0 && b[0] == '{' {
		b = append(append([]byte{'['}, b...), ']')
	}
	return json.Unmarshal(b, target)
}
func run(name string, args ...string) ([]byte, error) {
	p := platform.Find(name)
	if p == "" {
		return nil, fmt.Errorf("%s not installed", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return platform.Command(ctx, p, args...).Output()
}
func Interfaces() []VPNInterface {
	all, _ := net.Interfaces()
	out := []VPNInterface{}
	kinds := map[string]string{}
	physical := map[string]bool{}
	captureIDs := map[string]string{}
	if runtime.GOOS == "linux" {
		if b, e := run("ip", "-j", "-d", "link", "show"); e == nil {
			var rows []struct {
				Ifname   string
				Linkinfo struct {
					InfoKind string `json:"info_kind"`
				} `json:"linkinfo"`
			}
			json.Unmarshal(b, &rows)
			for _, r := range rows {
				kinds[r.Ifname] = r.Linkinfo.InfoKind
			}
		}
	}
	if b, e := run("wg", "show", "interfaces"); e == nil {
		for _, name := range strings.Fields(string(b)) {
			kinds[name] = "wireguard"
		}
	}
	if runtime.GOOS == "windows" {
		if b, e := run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-NetAdapter -IncludeHidden | Select-Object Name,InterfaceDescription,InterfaceGuid,HardwareInterface | ConvertTo-Json -Compress"); e == nil {
			var rows []struct {
				Name, InterfaceDescription, InterfaceGuid string
				HardwareInterface                         bool
			}
			if jsonRows(b, &rows) == nil {
				for _, r := range rows {
					physical[r.Name] = r.HardwareInterface
					captureIDs[r.Name] = `\Device\NPF_{` + strings.Trim(r.InterfaceGuid, "{}") + `}`
					description := strings.ToLower(r.InterfaceDescription)
					if strings.Contains(description, "wintun") || strings.Contains(description, "wireguard tunnel") {
						kinds[r.Name] = "tun"
					}
					if strings.Contains(description, "tap-windows") {
						kinds[r.Name] = "tap"
					}
				}
			}
		}
	}
	for _, n := range all {
		x := VPNInterface{Name: n.Name, Index: n.Index, MTU: n.MTU, State: n.Flags.String(), Type: "unknown", TypeEvidence: "net.Interfaces; no reliable tunnel-type evidence", Addresses: []string{}}
		if k := kinds[n.Name]; k != "" {
			x.Type = k
			x.TypeEvidence = "native link/driver or WireGuard control observation; provider may remain unknown"
			x.ConfirmedTunnel = k == "wireguard" || k == "tun" || k == "tap"
		}
		x.CaptureID = captureIDs[n.Name]
		x.ConfirmedPhysical = physical[n.Name]
		x.Loopback = n.Flags&net.FlagLoopback != 0
		if runtime.GOOS == "linux" {
			if _, e := os.Stat(filepath.Join("/sys/class/net", n.Name, "device")); e == nil {
				x.ConfirmedPhysical = true
			}
		}
		a, _ := n.Addrs()
		for _, v := range a {
			x.Addresses = append(x.Addresses, v.String())
		}
		out = append(out, x)
	}
	return out
}
func Routes() ([]Route, error) {
	out := []Route{}
	if runtime.GOOS == "windows" {
		b, e := run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-NetRoute -AddressFamily IPv4,IPv6 | Select-Object DestinationPrefix,NextHop,InterfaceIndex,InterfaceAlias,RouteMetric | ConvertTo-Json -Compress")
		if e != nil {
			return out, e
		}
		var rows []struct {
			DestinationPrefix, NextHop, InterfaceAlias string
			InterfaceIndex, RouteMetric                int
		}
		if e = jsonRows(b, &rows); e != nil {
			return out, e
		}
		for _, r := range rows {
			out = append(out, Route{r.DestinationPrefix, r.NextHop, r.InterfaceAlias, "Windows Get-NetRoute observation; policy routing may differ", r.InterfaceIndex, r.RouteMetric})
		}
		return out, nil
	}
	for _, family := range []string{"-4", "-6"} {
		b, e := run("ip", family, "-j", "route", "show", "table", "main")
		if e != nil {
			return out, e
		}
		var rows []struct {
			Dst, Gateway, Dev string
			Metric            int
		}
		if e = json.Unmarshal(b, &rows); e != nil {
			return out, e
		}
		for _, r := range rows {
			if r.Dst == "default" {
				if family == "-6" {
					r.Dst = "::/0"
				} else {
					r.Dst = "0.0.0.0/0"
				}
			}
			out = append(out, Route{Destination: r.Dst, Gateway: r.Gateway, Interface: r.Dev, Metric: r.Metric, Evidence: "Linux main routing table snapshot; policy routing may differ"})
		}
	}
	return out, nil
}
func processes() []Instance {
	out := []Instance{}
	known := map[string]string{"wireguard": "wireguard", "wireguard.exe": "wireguard", "openvpn": "openvpn", "openvpn.exe": "openvpn", "xray": "xray", "xray.exe": "xray", "v2ray": "v2ray", "v2ray.exe": "v2ray", "sing-box": "singbox", "sing-box.exe": "singbox", "v2rayn": "v2rayn", "v2rayn.exe": "v2rayn"}
	if runtime.GOOS == "windows" {
		b, e := run("tasklist", "/FO", "CSV", "/NH")
		if e != nil {
			return out
		}
		rows, _ := csv.NewReader(strings.NewReader(string(b))).ReadAll()
		for _, r := range rows {
			if len(r) < 2 {
				continue
			}
			provider, ok := known[strings.ToLower(r[0])]
			if !ok {
				continue
			}
			pid, _ := strconv.Atoi(r[1])
			out = append(out, Instance{ID: provider + "-" + r[1], Provider: provider, Process: r[0], PID: pid, State: "PROCESS_OBSERVED", Evidence: "Process presence does not establish VPN connectivity or routing"})
		}
		return out
	}
	b, e := run("ps", "-eo", "pid=,comm=")
	if e != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		p := strings.Fields(line)
		if len(p) < 2 {
			continue
		}
		if provider, ok := known[strings.ToLower(p[1])]; ok {
			pid, _ := strconv.Atoi(p[0])
			out = append(out, Instance{ID: provider + "-" + p[0], Provider: provider, Process: p[1], PID: pid, State: "PROCESS_OBSERVED", Evidence: "Process presence only; route/handshake evidence required"})
		}
	}
	return out
}
func wireguardPeers() []Instance {
	out := []Instance{}
	b, e := run("wg", "show", "all", "endpoints")
	if e != nil {
		return out
	}
	lookup := map[string]int{}
	for _, line := range strings.Split(string(b), "\n") {
		v := strings.Fields(line)
		if len(v) < 3 {
			continue
		}
		key := v[0] + "|" + v[1]
		lookup[key] = len(out)
		hash := sha256.Sum256([]byte(key))
		out = append(out, Instance{ID: "wg-" + hex.EncodeToString(hash[:8]), Provider: "wireguard", Interface: v[0], Endpoint: v[2], Transport: "UDP", State: "PEER_CONFIG_OBSERVED", Evidence: "wg endpoints observation; no private key requested"})
	}
	if b, e = run("wg", "show", "all", "latest-handshakes"); e == nil {
		for _, line := range strings.Split(string(b), "\n") {
			v := strings.Fields(line)
			if len(v) < 3 {
				continue
			}
			if i, ok := lookup[v[0]+"|"+v[1]]; ok {
				out[i].LatestHandshake, _ = strconv.ParseInt(v[2], 10, 64)
			}
		}
	}
	if b, e = run("wg", "show", "all", "transfer"); e == nil {
		for _, line := range strings.Split(string(b), "\n") {
			v := strings.Fields(line)
			if len(v) < 4 {
				continue
			}
			if i, ok := lookup[v[0]+"|"+v[1]]; ok {
				if n, e := strconv.ParseUint(v[2], 10, 64); e == nil {
					out[i].Downloaded = &n
				}
				if n, e := strconv.ParseUint(v[3], 10, 64); e == nil {
					out[i].Uploaded = &n
				}
			}
		}
	}
	return out
}

type Path struct{ Destination, Classification, Layer, Interface, Gateway, VPN, Evidence, Confidence string }

func ObservePath(destination, captureInterface string, routes []Route, interfaces []VPNInterface, instances []Instance) Path {
	x := Path{Destination: destination, Classification: "VPN_UNKNOWN", Layer: "UNKNOWN", Confidence: "unknown", Evidence: "Insufficient route/interface evidence"}
	addr, e := netip.ParseAddr(destination)
	if e != nil {
		return x
	}
	best := -1
	metric := int(^uint(0) >> 1)
	var route *Route
	for i, r := range routes {
		p, e := netip.ParsePrefix(r.Destination)
		if e == nil && p.Contains(addr) && (p.Bits() > best || p.Bits() == best && r.Metric < metric) {
			best = p.Bits()
			metric = r.Metric
			route = &routes[i]
		}
	}
	if route == nil {
		return x
	}
	x.Interface = route.Interface
	x.Gateway = route.Gateway
	x.Evidence = route.Evidence
	x.Confidence = "inferred from route snapshot; per-flow routing not proven"
	var observed *VPNInterface
	for i, in := range interfaces {
		if strings.EqualFold(in.Name, captureInterface) || in.CaptureID != "" && strings.EqualFold(in.CaptureID, captureInterface) {
			observed = &interfaces[i]
			break
		}
	}
	if observed == nil || !(observed.Name == route.Interface || route.Index > 0 && observed.Index == route.Index) {
		x.Evidence += "; capture interface cannot be matched to the selected route"
		return x
	}
	for _, in := range interfaces {
		if (in.Name == route.Interface || route.Index > 0 && in.Index == route.Index) && in.ConfirmedTunnel {
			x.Classification = "VPN_TUN"
			x.Layer = "INNER"
			x.Evidence += "; confirmed tunnel link type"
			return x
		}
	}
	for _, in := range instances {
		host, _, e := net.SplitHostPort(in.Endpoint)
		if e == nil && host == destination {
			x.Classification = "VPN_TUN"
			x.Layer = "OUTER"
			x.VPN = in.ID
			x.Evidence += "; destination matches observed VPN peer endpoint; encrypted outer traffic"
			return x
		}
	}
	if observed.ConfirmedPhysical || observed.Loopback {
		x.Classification = "DIRECT"
		x.Layer = "DIRECT"
		x.Evidence += "; capture matches a physical/loopback route; proxy use and policy routing remain unproven"
	}
	return x
}
