package method01

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
)

func LoadSettings(path string) (Settings, error) {
	s := Settings{Targets: []Target{}}
	if path == "" {
		return s, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return s, e
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 65537))
	d.DisallowUnknownFields()
	if e = d.Decode(&s); e != nil {
		return s, e
	}
	if s.Targets == nil {
		s.Targets = []Target{}
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return s, fmt.Errorf("configuration must contain one JSON object")
	}
	if len(s.Targets) > 32 {
		return s, fmt.Errorf("at most 32 destinations are supported")
	}
	names := map[string]bool{}
	for _, t := range s.Targets {
		ip := net.ParseIP(t.IP)
		if t.Name == "" || names[t.Name] || ip == nil || ip.To4() == nil || ip.IsUnspecified() || ip.IsMulticast() || t.IP == "255.255.255.255" || t.Port < 1 || t.Port > 65535 || len(t.Interfaces) == 0 || len(t.Modes) == 0 {
			return s, fmt.Errorf("invalid or duplicate allowlisted destination %q", t.Name)
		}
		names[t.Name] = true
		for _, m := range t.Modes {
			if m != "DIRECT" && m != "VPN" {
				return s, fmt.Errorf("mode must be DIRECT or VPN")
			}
		}
	}
	return s, nil
}
func (s Settings) Resolve(r LiveRequest) (Target, error) {
	if !s.Enabled || !r.Activated {
		return Target{}, fmt.Errorf("live mode is disabled or explicit activation is missing")
	}
	if r.Profile != "A" && r.Profile != "B" && r.Profile != "C" {
		return Target{}, fmt.Errorf("select profile A, B or C")
	}
	if len(r.Payload) < 1 || len(r.Payload) > 512 {
		return Target{}, fmt.Errorf("controlled payload must contain 1–512 bytes")
	}
	for _, t := range s.Targets {
		if t.Name != r.TargetName {
			continue
		}
		iface, mode := false, false
		for _, i := range t.Interfaces {
			if i == r.Interface {
				iface = true
			}
		}
		for _, m := range t.Modes {
			if m == r.Mode {
				mode = true
			}
		}
		if !iface || !mode {
			return Target{}, fmt.Errorf("interface or mode is not allowlisted for this destination")
		}
		if t.PhysicalInterface == "" {
			return Target{}, fmt.Errorf("configure the physical capture interface")
		}
		if r.Mode == "DIRECT" && r.Interface != t.PhysicalInterface {
			return Target{}, fmt.Errorf("DIRECT mode must use the configured physical interface")
		}
		if r.Mode == "VPN" {
			ip := net.ParseIP(t.VPNPeerIP)
			if r.Interface == t.PhysicalInterface || ip == nil || ip.IsUnspecified() || ip.IsMulticast() || t.VPNPeerPort < 1 || t.VPNPeerPort > 65535 || (t.VPNTransport != "tcp" && t.VPNTransport != "udp") {
				return Target{}, fmt.Errorf("VPN mode requires a distinct inner interface and configured outer peer IP, port and tcp/udp transport")
			}
		}
		return t, nil
	}
	return Target{}, fmt.Errorf("destination is not in the operator's configured allowlist")
}
