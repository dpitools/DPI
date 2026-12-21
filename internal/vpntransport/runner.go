package vpntransport

import (
	"context"
	"fmt"
	"medodpi/internal/packet"
	"net"
	"strings"
	"sync"
	"time"
)

// Config describes a narrowly scoped outer VPN transport experiment. Target
// is the VPN server, not a website; the rule is removed when the run stops.
type Config struct {
	Method    int
	Variant   int
	Target    string
	DecoySNI  string
	Port      int
	Duration  time.Duration
	Confirmed bool
}

type Status struct {
	ID, State, Target, ResolvedIP, Interface, DecoySNI, Error, Evidence string
	Method, Variant, Port, Queue                                        int
	PacketsSeen, CandidatesTransmitted                                  uint64
	OriginalSHA256, CandidateSHA256                                     string
	Started, Ended                                                      time.Time
}

type Runner struct {
	mu         sync.Mutex
	statusMu   sync.RWMutex
	active     bool
	status     Status
	cancel     context.CancelFunc
	stop       func() error
	stopping   chan struct{}
	closed     bool
	generation uint64
}

func New() *Runner { return &Runner{} }

func (r *Runner) Start(parent context.Context, c Config) (Status, error) {
	if !c.Confirmed {
		return Status{}, fmt.Errorf("explicitly authorize the VPN transport experiment")
	}
	if c.Method != 3 {
		return Status{}, fmt.Errorf("outer VPN transport currently supports Method 3 only")
	}
	if c.Variant != 0 && c.Variant != 1 {
		return Status{}, fmt.Errorf("outer Method 3 supports corrupted TCP checksum (variant 0) or valid-checksum control (variant 1); Linux repairs the IPv4 checksum in variant 2")
	}
	if c.Port < 1 || c.Port > 65535 {
		return Status{}, fmt.Errorf("VPN server port must be between 1 and 65535")
	}
	if c.Duration == 0 {
		c.Duration = 5 * time.Minute
	}
	if c.Duration < 0 || c.Duration > 5*time.Minute {
		return Status{}, fmt.Errorf("duration must be between one nanosecond and five minutes")
	}
	if c.DecoySNI == "" {
		c.DecoySNI = "example.com"
	}
	if !validHostname(c.DecoySNI) {
		return Status{}, fmt.Errorf("decoy SNI must be a DNS hostname")
	}
	if _, err := packet.BuildClientHello(c.DecoySNI, 0); err != nil {
		return Status{}, err
	}
	ip, err := resolvePublicIPv4Context(parent, c.Target)
	if err != nil {
		return Status{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return Status{}, fmt.Errorf("transport runner is closed")
	}
	if r.stopping != nil {
		select {
		case <-r.stopping:
		default:
			return Status{}, fmt.Errorf("transport cleanup is in progress")
		}
	}
	if r.active {
		r.statusMu.RLock()
		status := r.status
		r.statusMu.RUnlock()
		return status, fmt.Errorf("an outer VPN transport experiment is already active")
	}
	if err := parent.Err(); err != nil {
		return Status{}, err
	}
	r.generation++
	generation := r.generation
	ctx, cancel := context.WithCancel(parent)
	r.statusMu.Lock()
	r.status = Status{Method: c.Method, Variant: c.Variant, Target: c.Target, DecoySNI: c.DecoySNI, ResolvedIP: ip.String(), Port: c.Port, Started: time.Now().UTC(), State: "STARTING_QUEUE"}
	r.statusMu.Unlock()
	update := func(mut func(*Status)) {
		r.statusMu.Lock()
		mut(&r.status)
		r.statusMu.Unlock()
	}
	platformStatus, stop, err := startPlatform(ctx, c, ip, update)
	if err != nil {
		cancel()
		r.statusMu.Lock()
		r.status.State, r.status.Error, r.status.Ended = "FAILED", err.Error(), time.Now().UTC()
		r.statusMu.Unlock()
		return Status{}, err
	}
	r.statusMu.Lock()
	if r.status.State == "STARTING_QUEUE" {
		r.status.State = "RUNNING_WAITING_FOR_VPN_PACKET"
	}
	r.status.ID, r.status.Queue = platformStatus.ID, platformStatus.Queue
	r.status.Evidence = "A candidate packet is transmitted only after a real outbound TCP payload packet to the configured VPN server is observed. The original packet is then accepted. This measures client-side packet processing, not DPI receipt or bypass success."
	status := r.status
	r.statusMu.Unlock()
	r.active, r.cancel, r.stop, r.stopping = true, cancel, stop, nil
	timer := time.NewTimer(c.Duration)
	go func() {
		defer timer.Stop()
		select {
		case <-ctx.Done():
			r.stopGeneration(generation)
		case <-timer.C:
			r.stopGeneration(generation)
		}
	}()
	return status, nil
}

func (r *Runner) Stop() Status { return r.stopGeneration(0) }
func (r *Runner) stopGeneration(generation uint64) Status {
	r.mu.Lock()
	if generation != 0 && generation != r.generation {
		r.mu.Unlock()
		return r.Status()
	}
	if !r.active {
		done := r.stopping
		r.mu.Unlock()
		if done != nil {
			<-done
		}
		return r.Status()
	}
	cancel, stop := r.cancel, r.stop
	r.active = false
	done := make(chan struct{})
	r.stopping = done
	r.mu.Unlock()
	defer close(done)
	cancel()
	var stopErr error
	if stop != nil {
		stopErr = stop()
	}
	r.mu.Lock()
	r.statusMu.Lock()
	if stopErr != nil {
		r.status.State = "CLEANUP_FAILED"
		r.status.Error = stopErr.Error()
	}
	if r.status.Ended.IsZero() {
		r.status.Ended = time.Now().UTC()
	}
	if r.status.State == "RUNNING_WAITING_FOR_VPN_PACKET" || r.status.State == "RUNNING" {
		r.status.State = "STOPPED"
	}
	status := r.status
	r.statusMu.Unlock()
	r.mu.Unlock()
	return status
}

func (r *Runner) Status() Status {
	r.statusMu.RLock()
	defer r.statusMu.RUnlock()
	return r.status
}

func (r *Runner) Close() { r.mu.Lock(); r.closed = true; r.mu.Unlock(); r.Stop() }

func resolvePublicIPv4(target string) (net.IP, error) {
	return resolvePublicIPv4Context(context.Background(), target)
}
func resolvePublicIPv4Context(parent context.Context, target string) (net.IP, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	if ip := net.ParseIP(target); ip != nil {
		if v4 := ip.To4(); v4 != nil && v4.IsGlobalUnicast() && !v4.IsPrivate() && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
			return v4, nil
		}
		return nil, fmt.Errorf("VPN server must resolve to a public IPv4 address")
	}
	if target == "" {
		return nil, fmt.Errorf("VPN server hostname is required")
	}
	addresses, err := net.DefaultResolver.LookupIP(ctx, "ip4", target)
	if err != nil {
		return nil, fmt.Errorf("VPN server DNS lookup failed: %w", err)
	}
	for _, ip := range addresses {
		if v4 := ip.To4(); v4 != nil && v4.IsGlobalUnicast() && !v4.IsPrivate() && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
			return v4, nil
		}
	}
	return nil, fmt.Errorf("VPN server has no verified public IPv4 address")
}

func validHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 || net.ParseIP(host) != nil {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
