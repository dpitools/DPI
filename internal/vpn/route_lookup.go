package vpn

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"strings"
)

var (
	ErrInvalidRouteTarget     = errors.New("target must be an IPv4 or IPv6 address")
	ErrRouteLookupUnsupported = errors.New("destination-specific route lookup is supported on Linux only")
)

type DestinationRoute struct {
	Target    string
	Type      string
	Interface string
	Gateway   string
	Source    string
	Table     string
	Metric    int
	Scope     string
	Evidence  string
}

// LookupDestinationRoute asks the Linux kernel which route it would select for
// a literal destination. It does not send a packet or change routing state.
func LookupDestinationRoute(target string) (DestinationRoute, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(target))
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return DestinationRoute{}, ErrInvalidRouteTarget
	}
	if runtime.GOOS != "linux" {
		return DestinationRoute{}, ErrRouteLookupUnsupported
	}
	addr = addr.Unmap()
	family := "-4"
	if addr.Is6() {
		family = "-6"
	}
	output, err := run("ip", family, "-j", "route", "get", addr.String())
	if err != nil {
		return DestinationRoute{}, fmt.Errorf("Linux route lookup failed: %w", err)
	}
	return parseDestinationRoute(addr.String(), output)
}

func parseDestinationRoute(target string, output []byte) (DestinationRoute, error) {
	var rows []struct {
		Type    string          `json:"type"`
		Gateway string          `json:"gateway"`
		Dev     string          `json:"dev"`
		Prefsrc string          `json:"prefsrc"`
		Src     string          `json:"src"`
		Table   json.RawMessage `json:"table"`
		Metric  int             `json:"metric"`
		Scope   string          `json:"scope"`
	}
	if err := json.Unmarshal(output, &rows); err != nil {
		return DestinationRoute{}, fmt.Errorf("parse Linux route lookup: %w", err)
	}
	if len(rows) == 0 {
		return DestinationRoute{}, errors.New("Linux returned no route for this destination")
	}
	row := rows[0]
	source := row.Prefsrc
	if source == "" {
		source = row.Src
	}
	table := ""
	if len(row.Table) > 0 && string(row.Table) != "null" {
		if err := json.Unmarshal(row.Table, &table); err != nil {
			table = strings.Trim(string(row.Table), `"`)
		}
	}
	return DestinationRoute{
		Target: target, Type: row.Type, Interface: row.Dev, Gateway: row.Gateway,
		Source: source, Table: table, Metric: row.Metric, Scope: row.Scope,
		Evidence: "Linux iproute2 kernel route lookup at request time; a proxy, per-application rule, or other process may use a different path",
	}, nil
}
