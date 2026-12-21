package vpn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
)

type Provider struct {
	ID, Name, Binary, Version, Mode, Note string
	Installed, CanConnect                 bool
}
type Profile struct {
	ID, Name, Provider, Mode, File string
	Created                        string
}
type Instance struct {
	ID, Provider, Process, State, Interface, Endpoint, Transport, Evidence string
	PID                                                                    int
	Uploaded, Downloaded                                                   *uint64
	LatestHandshake                                                        int64
	Managed                                                                bool
}
type Session struct {
	ID, Provider, ProfileID, State, Started, Ended, Error string
	PID                                                   int
}
type VPNInterface struct {
	Name, Type, TypeEvidence, State              string
	Index, MTU                                   int
	Addresses                                    []string
	ConfirmedTunnel, ConfirmedPhysical, Loopback bool
	CaptureID                                    string
}
type Route struct {
	Destination, Gateway, Interface, Evidence string
	Index, Metric                             int
}
type Adapter interface {
	Descriptor() Provider
	Validate([]byte) error
	Args(string) ([]string, error)
	Extension() string
}
type ProcessAdapter struct {
	Info      Provider
	Ext       string
	Arguments func(string) []string
	Validator func([]byte) error
}

func (a ProcessAdapter) Descriptor() Provider    { return a.Info }
func (a ProcessAdapter) Validate(b []byte) error { return a.Validator(b) }
func (a ProcessAdapter) Args(p string) ([]string, error) {
	if a.Arguments == nil {
		return nil, fmt.Errorf("%s has no supported lifecycle API", a.Info.Name)
	}
	return a.Arguments(p), nil
}
func (a ProcessAdapter) Extension() string { return a.Ext }

// Config readers in supported cores use case-insensitive struct keys. Reject
// duplicates and ambiguous key spellings before validating listener boundaries.
func jsonProfile(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	value, e := readJSON(dec)
	if e != nil {
		return fmt.Errorf("invalid or ambiguous JSON profile")
	}
	if _, e = dec.Token(); e != io.EOF {
		return fmt.Errorf("profile must contain one JSON value")
	}
	v, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("profile must be an object")
	}
	raw, exists := v["inbounds"]
	if exists {
		ins, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("inbounds must be an array")
		}
		for _, raw := range ins {
			in, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("each inbound must be an object")
			}
			typ, _ := in["type"].(string)
			protocol, _ := in["protocol"].(string)
			if typ == "tun" || protocol == "tun" {
				continue
			}
			listen, ok := in["listen"].(string)
			if !ok || !loopbackListener(listen) {
				return fmt.Errorf("all non-TUN inbounds must explicitly listen on a loopback IP")
			}
		}
	}
	if experimental, ok := v["experimental"].(map[string]any); ok {
		if clash, ok := experimental["clash_api"].(map[string]any); ok {
			if endpoint, ok := clash["external_controller"].(string); ok && endpoint != "" {
				host, _, e := net.SplitHostPort(endpoint)
				if e != nil || !loopbackListener(host) {
					return fmt.Errorf("controller must bind to loopback")
				}
			}
		}
	}
	return nil
}
func loopbackListener(value string) bool {
	ip := net.ParseIP(value)
	return ip != nil && ip.IsLoopback()
}
func readJSON(dec *json.Decoder) (any, error) { return readJSONDepth(dec, 0) }
func readJSONDepth(dec *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, fmt.Errorf("JSON profile nesting exceeds bound")
	}
	token, e := dec.Token()
	if e != nil {
		return nil, e
	}
	switch token {
	case json.Delim('{'):
		out := map[string]any{}
		seen := map[string]bool{}
		for dec.More() {
			keyToken, e := dec.Token()
			if e != nil {
				return nil, e
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("invalid key")
			}
			fold := strings.ToLower(key)
			if seen[fold] {
				return nil, fmt.Errorf("duplicate key")
			}
			seen[fold] = true
			switch fold {
			case "inbounds", "listen", "type", "protocol", "experimental", "clash_api", "external_controller":
				if key != fold {
					return nil, fmt.Errorf("ambiguous key spelling")
				}
			}
			v, e := readJSONDepth(dec, depth+1)
			if e != nil {
				return nil, e
			}
			out[key] = v
		}
		_, e = dec.Token()
		return out, e
	case json.Delim('['):
		out := []any{}
		for dec.More() {
			v, e := readJSONDepth(dec, depth+1)
			if e != nil {
				return nil, e
			}
			out = append(out, v)
		}
		_, e = dec.Token()
		return out, e
	default:
		return token, nil
	}
}

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 ._-]{0,79}$`)

func noHookProfile(b []byte) error {
	section := ""
	haveInterface, havePeer := false, false
	allowed := map[string]map[string]bool{"Interface": {}, "Peer": {}}
	for _, k := range []string{"privatekey", "listenport", "address", "dns", "mtu", "table", "fwmark"} {
		allowed["Interface"][k] = true
	}
	for _, k := range []string{"publickey", "presharedkey", "allowedips", "endpoint", "persistentkeepalive"} {
		allowed["Peer"][k] = true
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == "" {
			continue
		}
		if line == "[Interface]" {
			if haveInterface {
				return fmt.Errorf("duplicate WireGuard interface section")
			}
			section = "Interface"
			haveInterface = true
			continue
		}
		if line == "[Peer]" {
			section = "Peer"
			havePeer = true
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 || !allowed[section][strings.ToLower(strings.TrimSpace(parts[0]))] {
			return fmt.Errorf("unsupported WireGuard directive; shell hooks and SaveConfig are not allowed")
		}
	}
	if !haveInterface || !havePeer {
		return fmt.Errorf("WireGuard profile requires [Interface] and [Peer]")
	}
	return nil
}

// Only supported client directives and explicitly delimited inline credentials
// are accepted. Unknown blocks must never hide directives from this validator.
func openVPNProfile(b []byte) error {
	allowed := map[string]bool{}
	for _, key := range strings.Fields("client tls-client dev dev-type proto remote remote-random remote-random-hostname resolv-retry nobind persist-key persist-tun remote-cert-tls verify-x509-name cipher data-ciphers data-ciphers-fallback auth auth-nocache auth-retry auth-user-pass ca cert key pkcs12 extra-certs secret tls-auth tls-crypt tls-crypt-v2 key-direction verb mute mute-replay-warnings connect-retry connect-retry-max connect-timeout keepalive ping ping-restart ping-exit reneg-sec reneg-bytes reneg-pkts tls-version-min tls-version-max tls-cipher tls-ciphersuites tls-cert-profile pull pull-filter route route-ipv6 route-nopull route-metric route-delay redirect-gateway redirect-private dhcp-option tun-mtu mssfix explicit-exit-notify float sndbuf rcvbuf socket-flags fast-io allow-compression compress comp-lzo topology ifconfig ifconfig-ipv6 ifconfig-noexec route-noexec setenv setenv-safe ignore-unknown-option peer-fingerprint x509-username-field") {
		allowed[key] = true
	}
	credentials := map[string]bool{}
	for _, key := range strings.Fields("ca cert key pkcs12 extra-certs secret tls-auth tls-crypt tls-crypt-v2 auth-user-pass") {
		credentials[key] = true
	}
	inline := ""
	connection := false
	remote := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if inline != "" {
			if line == "</"+inline+">" {
				inline = ""
			} else if strings.HasPrefix(line, "<") || strings.HasPrefix(line, "</") {
				return fmt.Errorf("mismatched OpenVPN inline block")
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "<") {
			if line == "<connection>" && !connection {
				connection = true
				continue
			}
			if line == "</connection>" && connection {
				connection = false
				continue
			}
			tag := strings.TrimSuffix(strings.TrimPrefix(line, "<"), ">")
			if line == "<"+tag+">" && credentials[tag] {
				inline = tag
				continue
			}
			return fmt.Errorf("unsupported or mismatched OpenVPN block")
		}
		parts := strings.Fields(line)
		key := strings.TrimPrefix(parts[0], "--")
		if !allowed[key] {
			return fmt.Errorf("unsupported OpenVPN client directive (scripts, plugins and file outputs are not allowed)")
		}
		if key == "remote" {
			if len(parts) < 2 {
				return fmt.Errorf("remote requires an endpoint")
			}
			remote = true
		}
		if credentials[key] && len(parts) > 1 && parts[1] != "[inline]" {
			return fmt.Errorf("credential files must use inline data")
		}
		if key == "setenv" || key == "setenv-safe" {
			if len(parts) > 1 && strings.EqualFold(parts[1], "opt") {
				return fmt.Errorf("optional directive indirection is not allowed")
			}
		}
	}
	if inline != "" || connection {
		return fmt.Errorf("unterminated OpenVPN block")
	}
	if !remote {
		return fmt.Errorf("OpenVPN profile requires a remote directive")
	}
	return nil
}
