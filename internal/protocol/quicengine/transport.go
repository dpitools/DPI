package quicengine

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"time"
)

type TransportCapability struct {
	ID, Implementation, Version, Status, Reason string
	SupportsMigration                           bool
}
type MigrationConfig struct {
	ServerAddress, InitialLocalAddress, NewLocalAddress string
	Timeout                                             time.Duration
	ExpectedApplicationSHA256                           string
}
type MigrationResult struct {
	Capability                                                                             TransportCapability
	EndpointHandshakeCompleted, PathValidated, ConnectionContinuous, ApplicationContinuous bool
	ConnectionIDs                                                                          []string
	Events                                                                                 []PathEvent
	BeforeSHA256, AfterSHA256                                                              string
	RTTBefore, RTTAfter                                                                    *time.Duration
	Evidence                                                                               string
	ApplicationRoundTripBeforeMS, ApplicationRoundTripAfterMS                              float64
}

// TransportAdapter is the boundary for a real migration-capable QUIC library or
// cooperating helper. Packet fixtures and passive address changes never supply
// this capability. No adapter is registered merely because UDP is available.
type TransportAdapter interface {
	Capability() TransportCapability
	RunMigration(context.Context, MigrationConfig) (MigrationResult, error)
}

func MigrationCapability() TransportCapability {
	return TransportCapability{ID: "quic-migration-transport", Implementation: "quic-go disposable loopback adapter", Version: "v0.62.0", Status: "LOCAL_ENDPOINT_AVAILABLE", SupportsMigration: true, Reason: "Local endpoint experiments can validate a real QUIC handshake, path probe, switch and application continuity. External lab and censorship paths remain unvalidated."}
}
func RunMigration(ctx context.Context, c MigrationConfig, adapter TransportAdapter) (MigrationResult, error) {
	if adapter == nil {
		capability := MigrationCapability()
		capability.Status, capability.SupportsMigration = "BLOCKED", false
		return MigrationResult{Capability: capability}, fmt.Errorf("a concrete migration transport adapter is required")
	}
	capability := adapter.Capability()
	if !capability.SupportsMigration {
		return MigrationResult{Capability: capability}, fmt.Errorf("transport does not expose validated migration support")
	}
	if c.Timeout <= 0 || c.Timeout > 30*time.Second {
		return MigrationResult{}, fmt.Errorf("migration timeout must be greater than zero and at most 30 seconds")
	}
	// These entry points permit isolated local test endpoints only. No route,
	// firewall, VPN or system network configuration is changed by this package.
	for _, address := range []string{c.ServerAddress, c.InitialLocalAddress, c.NewLocalAddress} {
		host, port, e := net.SplitHostPort(address)
		number, portErr := strconv.Atoi(port)
		ip := net.ParseIP(host)
		if e != nil || portErr != nil || number < 0 || number > 65535 || ip == nil || !ip.IsLoopback() {
			return MigrationResult{}, fmt.Errorf("migration adapter requires explicit loopback endpoint addresses")
		}
	}
	if c.InitialLocalAddress == c.NewLocalAddress {
		return MigrationResult{}, fmt.Errorf("migration requires two distinct local addresses")
	}
	if digest, e := hex.DecodeString(c.ExpectedApplicationSHA256); e != nil || len(digest) != 32 {
		return MigrationResult{}, fmt.Errorf("expected application SHA256 is required")
	}
	if e := ctx.Err(); e != nil {
		return MigrationResult{}, e
	}
	timeout, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	r, e := adapter.RunMigration(timeout, c)
	r.Capability = capability
	if e != nil {
		return r, e
	}
	if !r.EndpointHandshakeCompleted || !r.PathValidated || !r.ConnectionContinuous || !r.ApplicationContinuous || r.BeforeSHA256 != c.ExpectedApplicationSHA256 || r.AfterSHA256 != c.ExpectedApplicationSHA256 {
		return r, fmt.Errorf("transport did not establish validated path migration with expected application continuity")
	}
	return r, nil
}
