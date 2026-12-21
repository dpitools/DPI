package capture

import (
	"bufio"

	"container/list"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/google/gopacket/pcapgo"
	"io"
	"medodpi/internal/displayfilter"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"medodpi/internal/platform"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Interface struct {
	ID, Name, Description, MAC, Backend, Status, Permission string
	Index, MTU                                              int
	Addresses                                               []string
	CaptureSupported                                        bool
}
type File struct {
	Interface, Direction, CaptureBackend string
	Channel, CorrelationID, VPNSessionID string
	ID, Name, Path, Kind                 string
	Created                              time.Time
	Size                                 int64
}
type Stats struct {
	Channel, CorrelationID, VPNSessionID                                                                  string
	State, Error, FileID, Interface                                                                       string
	Packets, Bytes, DecodeErrors, Warnings, DisplayEvicted, PipelineDrops, StorageFailures, FlowEvictions uint64
	BackendDrops                                                                                          *uint64
	Started                                                                                               time.Time
	Protocols                                                                                             map[string]uint64
	Retained                                                                                              int
	Paused                                                                                                bool
}
type Traffic struct {
	Time           int64
	Packets, Bytes uint64
}
type Config struct {
	// Direction uses Linux tcpdump/libpcap capture direction independently of
	// address-based traffic guesses. Empty retains the existing dumpcap path.
	Direction                                string
	Interface, Filter                        string
	Promiscuous                              bool
	Snaplen, BufferMB, Duration, PacketLimit int
}
type Manager struct {
	channel, correlationID, vpnSessionID string
	opMu                                 sync.Mutex
	closed                               bool
	Mu                                   sync.RWMutex
	stats                                Stats
	ring                                 *list.List
	retainedCost                         int
	index                                map[uint64]*packet.Packet
	pos, limit                           int
	tracker                              *flow.Tracker
	traffic                              []Traffic
	cancel                               context.CancelFunc
	done                                 chan struct{}
	ready                                chan struct{}
	Root                                 string
	files                                map[string]File
	OnFile                               func(File) error
}

func ID() string { b := make([]byte, 12); rand.Read(b); return hex.EncodeToString(b) }
func New(root string) *Manager {
	return &Manager{Root: root, ring: list.New(), stats: Stats{State: "idle", Protocols: map[string]uint64{}}, limit: 12000, index: map[uint64]*packet.Packet{}, tracker: flow.New(), files: map[string]File{}}
}
func Interfaces() ([]Interface, error) {
	native, e := net.Interfaces()
	if e != nil {
		return nil, e
	}
	out := []Interface{}
	byName := map[string]net.Interface{}
	for _, n := range native {
		byName[n.Name] = n
	}
	backend := platform.Find("dumpcap")
	if backend == "" {
		for _, n := range native {
			a, _ := n.Addrs()
			x := Interface{ID: n.Name, Name: n.Name, MAC: n.HardwareAddr.String(), Index: n.Index, MTU: n.MTU, Status: n.Flags.String(), Backend: "unavailable", Permission: "install dumpcap + libpcap/Npcap", Addresses: []string{}}
			for _, v := range a {
				x.Addresses = append(x.Addresses, v.String())
			}
			out = append(out, x)
		}
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	b, e := platform.Command(ctx, backend, "-D").Output()
	if e != nil {
		return nil, fmt.Errorf("capture interface discovery: %w; check capture permissions", e)
	}
	rx := regexp.MustCompile(`^\d+\. (\S+)(?: \((.*)\))?$`)
	for _, l := range strings.Split(string(b), "\n") {
		m := rx.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		name := m[2]
		if name == "" {
			name = m[1]
		}
		n, ok := byName[name]
		if !ok {
			n = byName[m[1]]
		}
		x := Interface{ID: m[1], Name: name, Description: name, Backend: "dumpcap / libpcap-Npcap", CaptureSupported: true, Permission: "enumerated; start may still require permission", Index: n.Index, MTU: n.MTU, MAC: n.HardwareAddr.String(), Status: n.Flags.String(), Addresses: []string{}}
		if a, e := n.Addrs(); e == nil {
			for _, v := range a {
				x.Addresses = append(x.Addresses, v.String())
			}
		}
		out = append(out, x)
	}
	return out, nil
}
func (m *Manager) reset(state string) {
	m.stats = Stats{Channel: m.channel, CorrelationID: m.correlationID, VPNSessionID: m.vpnSessionID, State: state, Started: time.Now().UTC(), Protocols: map[string]uint64{}}
	m.ring = list.New()
	m.retainedCost = 0
	m.index = map[uint64]*packet.Packet{}
	m.pos = 0
	m.tracker = flow.New()
	m.traffic = nil
}
func (m *Manager) add(p *packet.Packet) {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	m.stats.Packets++
	m.stats.Bytes += uint64(p.Length)
	if len(p.Warnings) > 0 {
		m.stats.Warnings += uint64(len(p.Warnings))
	}
	if p.DecodeError {
		m.stats.DecodeErrors++
	}
	m.tracker.Add(p)
	m.stats.Protocols[p.Protocol]++
	cost := len(p.Raw)*3 + 4096
	if m.ring == nil {
		m.ring = list.New()
	}
	for m.ring.Len() > 0 && (m.ring.Len() >= m.limit || m.retainedCost+cost > 64*1024*1024) {
		front := m.ring.Front()
		old := front.Value.(*packet.Packet)
		m.retainedCost -= len(old.Raw)*3 + 4096
		delete(m.index, old.Number)
		m.ring.Remove(front)
		m.stats.DisplayEvicted++
	}
	m.ring.PushBack(p)
	m.retainedCost += cost
	m.index[p.Number] = p
	sec := p.Timestamp.Unix()
	n := len(m.traffic)
	if n == 0 || m.traffic[n-1].Time != sec {
		m.traffic = append(m.traffic, Traffic{Time: sec})
		if len(m.traffic) > 600 {
			m.traffic = m.traffic[1:]
		}
	}
	m.traffic[len(m.traffic)-1].Packets++
	m.traffic[len(m.traffic)-1].Bytes += uint64(p.Length)
}
func (m *Manager) Status() Stats {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	return m.statusLocked()
}
func (m *Manager) statusLocked() Stats {
	s := m.stats
	s.Retained = len(m.index)
	s.FlowEvictions = m.tracker.Evictions
	s.Protocols = map[string]uint64{}
	for k, v := range m.stats.Protocols {
		s.Protocols[k] = v
	}
	return s
}
func (m *Manager) Pause(v bool) { m.Mu.Lock(); m.stats.Paused = v; m.Mu.Unlock() }
func (m *Manager) Packets(expr string, after uint64, offset, limit int) ([]*packet.Packet, int, error) {
	return m.PacketsOrder(expr, after, offset, limit, false)
}
func (m *Manager) PacketsOrder(expr string, after uint64, offset, limit int, descending bool) ([]*packet.Packet, int, error) {
	pred, e := displayfilter.Compile(expr)
	if e != nil {
		return nil, 0, e
	}
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	rows := make([]*packet.Packet, 0, len(m.index))
	for element := m.ring.Front(); element != nil; element = element.Next() {
		p := element.Value.(*packet.Packet)
		if p.Number > after && pred(p) {
			rows = append(rows, p)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if descending {
			return rows[i].Number > rows[j].Number
		}
		return rows[i].Number < rows[j].Number
	})
	count := len(rows)
	offset = max(0, min(offset, count))
	end := min(count, offset+max(1, min(limit, 2000)))
	return rows[offset:end], count, nil
}

// PacketBatch binds an SSE cursor and its statistics to one capture snapshot.
func (m *Manager) PacketBatch(session string, after uint64, limit int) ([]*packet.Packet, Stats, int, bool) {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	reset := session != m.stats.FileID || after > m.stats.Packets
	if reset {
		after = 0
	}
	rows := make([]*packet.Packet, 0, limit)
	pending := 0
	for e := m.ring.Front(); e != nil; e = e.Next() {
		p := e.Value.(*packet.Packet)
		if p.Number > after {
			if len(rows) < limit {
				rows = append(rows, p)
			} else {
				pending++
			}
		}
	}
	return rows, m.statusLocked(), pending, reset
}
func (m *Manager) FlowPackets(id string) []*packet.Packet {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	out := []*packet.Packet{}
	for e := m.ring.Front(); e != nil; e = e.Next() {
		p := e.Value.(*packet.Packet)
		if p.FlowID == id {
			out = append(out, p)
		}
	}
	return out
}
func (m *Manager) Packet(id uint64) *packet.Packet {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	return m.index[id]
}
func (m *Manager) Flows() []*flow.Flow {
	m.Mu.RLock()
	out := m.tracker.List()
	copy := make([]*flow.Flow, 0, len(out))
	for _, f := range out {
		copy = append(copy, f.SnapshotHeaders())
	}
	m.Mu.RUnlock()
	for _, f := range copy {
		f.CloneSegmentData()
	}
	return copy
}
func (m *Manager) Flow(id string) (*flow.Flow, []flow.Stream) {
	m.Mu.RLock()
	f := m.tracker.Flows[id]
	if f != nil {
		f = f.SnapshotHeaders()
	}
	m.Mu.RUnlock()
	if f == nil {
		return nil, nil
	}
	f.CloneSegmentData()
	return f, f.Stream("first")
}
func (m *Manager) Stream(id, policy string) []flow.Stream {
	m.Mu.RLock()
	f := m.tracker.Flows[id]
	if f != nil {
		f = f.SnapshotHeaders()
	}
	m.Mu.RUnlock()
	if f == nil {
		return nil
	}
	f.CloneSegmentData()
	return f.Stream(policy)
}
func (m *Manager) Traffic() []Traffic {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	return append([]Traffic{}, m.traffic...)
}
func (m *Manager) Files() []File {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	out := []File{}
	for _, f := range m.files {
		x := f
		x.Path = ""
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}
func (m *Manager) File(id string) (File, bool) {
	m.Mu.RLock()
	defer m.Mu.RUnlock()
	f, ok := m.files[id]
	return f, ok
}
func (m *Manager) Register(f File) { m.Mu.Lock(); m.files[f.ID] = f; m.Mu.Unlock() }
func (m *Manager) Import(path, name string) error {
	return m.ImportContext(context.Background(), path, name)
}
func (m *Manager) ImportContext(parent context.Context, path, name string) error {
	if !m.opMu.TryLock() {
		return fmt.Errorf("a capture operation is already active")
	}
	defer m.opMu.Unlock()
	m.Mu.Lock()
	if m.closed || m.cancel != nil {
		m.Mu.Unlock()
		return fmt.Errorf("stop the current session first")
	}
	previous := m.stats
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	m.cancel = cancel
	m.done = done
	m.stats.State = "loading"
	channel, group, session := m.channel, m.correlationID, m.vpnSessionID
	m.Mu.Unlock()
	defer func() { cancel(); m.Mu.Lock(); m.cancel = nil; close(done); m.Mu.Unlock() }()
	stage := New(m.Root)
	stage.SetContext(channel, group, session)
	stage.reset("loading")
	e := ValidateFileContext(ctx, path)
	if e == nil {
		var f *os.File
		f, e = os.Open(path)
		if e == nil {
			e = stage.consume(ctx, f)
			f.Close()
		}
	}
	if e == nil {
		e = ctx.Err()
	}
	if e != nil {
		m.Mu.Lock()
		m.stats = previous
		m.Mu.Unlock()
		return e
	}
	id := ID()
	info, e := os.Stat(path)
	if e != nil {
		m.Mu.Lock()
		m.stats = previous
		m.Mu.Unlock()
		return e
	}
	f := File{Channel: channel, CorrelationID: group, VPNSessionID: session, ID: id, Name: filepath.Base(name), Path: path, Kind: "imported", Created: time.Now().UTC(), Size: info.Size()}
	if m.OnFile != nil {
		if e = m.OnFile(f); e != nil {
			m.Mu.Lock()
			m.stats = previous
			m.stats.StorageFailures++
			m.Mu.Unlock()
			return fmt.Errorf("capture metadata persistence: %w", e)
		}
	}
	m.Mu.Lock()
	m.stats = stage.stats
	m.stats.State = "stopped"
	m.stats.FileID = id
	m.ring = stage.ring
	m.index = stage.index
	m.retainedCost = stage.retainedCost
	m.tracker = stage.tracker
	m.traffic = stage.traffic
	m.files[id] = f
	m.Mu.Unlock()
	return nil
}
func (m *Manager) consume(ctx context.Context, in io.Reader) error {
	r, e := NewReader(in)
	if e != nil {
		return e
	}
	var n uint64
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		b, ci, link, e := r.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		if len(b) > 1024*1024 {
			return fmt.Errorf("packet exceeds 1 MiB safety limit")
		}
		n++
		m.add(packet.Decode(b, ci, link, n))
	}
}
func (m *Manager) finish(id string, result error) {
	m.Mu.RLock()
	f := m.files[id]
	m.Mu.RUnlock()
	if st, e := os.Stat(f.Path); e == nil {
		f.Size = st.Size()
	}
	var persist error
	if m.OnFile != nil {
		persist = m.OnFile(f)
	}
	m.Mu.Lock()
	defer m.Mu.Unlock()
	m.files[id] = f
	if m.stats.FileID != id {
		return
	}
	m.stats.State = "stopped"
	if result != nil {
		m.stats.State = "error"
		m.stats.Error = result.Error()
	}
	if persist != nil {
		m.stats.StorageFailures++
		m.stats.State = "error"
		m.stats.Error = "metadata persistence: " + persist.Error()
	}
}
func (m *Manager) Start(cfg Config) error {
	if !m.opMu.TryLock() {
		return fmt.Errorf("a capture operation is already active")
	}
	defer m.opMu.Unlock()
	if cfg.Direction != "" && (runtime.GOOS != "linux" || (cfg.Direction != "in" && cfg.Direction != "out") || platform.Find("tcpdump") == "") {
		return fmt.Errorf("directional capture requires Linux tcpdump and direction in or out")
	}
	interfaces, e := Interfaces()
	if e != nil {
		return e
	}
	valid := false
	for _, i := range interfaces {
		if i.ID == cfg.Interface && i.CaptureSupported {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("interface was not discovered by the capture backend")
	}
	if cfg.Snaplen == 0 {
		cfg.Snaplen = 65535
	}
	if cfg.BufferMB == 0 {
		cfg.BufferMB = 16
	}
	if cfg.Snaplen < 64 || cfg.Snaplen > 262144 || cfg.BufferMB < 1 || cfg.BufferMB > 256 || cfg.Duration < 0 || cfg.Duration > 86400 || cfg.PacketLimit < 0 {
		return fmt.Errorf("invalid capture limits")
	}
	m.Mu.Lock()
	if m.closed || m.cancel != nil {
		m.Mu.Unlock()
		return fmt.Errorf("a session is already active")
	}
	dir := filepath.Join(m.Root, "captures", "live")
	if e = os.MkdirAll(dir, 0700); e != nil {
		m.Mu.Unlock()
		return e
	}
	id := ID()
	path := filepath.Join(dir, id+".pcap")
	archive, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		m.Mu.Unlock()
		return e
	}
	m.reset("capturing")
	m.ready = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	if cfg.Direction != "" && cfg.Duration > 0 {
		cancel()
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(cfg.Duration)*time.Second)
	}
	done := make(chan struct{})
	m.cancel = cancel
	m.done = done
	release := func() { m.Mu.Lock(); m.cancel = nil; close(done); m.Mu.Unlock() }
	m.stats.FileID = id
	m.stats.Interface = cfg.Interface
	m.files[id] = File{Channel: m.channel, CorrelationID: m.correlationID, VPNSessionID: m.vpnSessionID, ID: id, Name: id + ".pcap", Path: path, Kind: "live", Created: time.Now().UTC()}
	file := m.files[id]
	file.Interface, file.Direction, file.CaptureBackend = cfg.Interface, cfg.Direction, "dumpcap"
	if cfg.Direction != "" {
		file.CaptureBackend = "tcpdump/libpcap -Q"
	}
	m.files[id] = file
	m.Mu.Unlock()
	args := []string{"-i", cfg.Interface, "-P", "-w", "-", "-s", strconv.Itoa(cfg.Snaplen), "-B", strconv.Itoa(cfg.BufferMB)}
	if !cfg.Promiscuous {
		args = append(args, "-p")
	}
	if cfg.Filter != "" {
		args = append(args, "-f", cfg.Filter)
	}
	if cfg.Duration > 0 {
		args = append(args, "-a", "duration:"+strconv.Itoa(cfg.Duration))
	}
	if cfg.PacketLimit > 0 {
		args = append(args, "-c", strconv.Itoa(cfg.PacketLimit))
	}
	backend := platform.Find("dumpcap")
	if cfg.Direction != "" {
		backend = platform.Find("tcpdump")
		args = []string{"-n", "-i", cfg.Interface, "-Q", cfg.Direction, "--immediate-mode", "-U", "--time-stamp-precision=nano", "-s", strconv.Itoa(cfg.Snaplen), "-B", strconv.Itoa(cfg.BufferMB * 1024), "-w", "-"}
		if !cfg.Promiscuous {
			args = append(args, "-p")
		}
		if cfg.PacketLimit > 0 {
			args = append(args, "-c", strconv.Itoa(cfg.PacketLimit))
		}
		if cfg.Filter != "" {
			args = append(args, cfg.Filter)
		}
	}
	cmd := platform.Command(ctx, backend, args...)
	platform.GracefulCaptureStop(cmd)
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		archive.Close()
		cancel()
		m.finish(id, e)
		release()
		return e
	}
	var stderr platform.LimitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Start(); e != nil {
		archive.Close()
		cancel()
		m.finish(id, e)
		release()
		return e
	}
	go func() {
		defer release()
		defer func() {
			if value := recover(); value != nil {
				cancel()
				cmd.Wait()
				archive.Close()
				m.finish(id, fmt.Errorf("capture processing failed"))
			}
		}()
		readErr := m.consumeArchive(stdout, archive)
		stopped := ctx.Err() != nil
		if readErr != nil && !stopped {
			cancel()
		}
		waitErr := cmd.Wait()
		closeErr := archive.Close()
		var result error
		if !stopped {
			result = readErr
			if waitErr != nil {
				message := strings.TrimSpace(stderr.String())
				if message == "" {
					message = waitErr.Error()
				}
				result = fmt.Errorf("capture backend: %s", message)
			}
		}
		if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, os.ErrClosed) && stopped {
			result = readErr
		}
		if closeErr != nil {
			result = closeErr
			m.Mu.Lock()
			m.stats.StorageFailures++
			m.Mu.Unlock()
		}
		cancel()
		m.finish(id, result)
	}()
	return nil
}
func (m *Manager) Stop() {
	m.Mu.RLock()
	cancel := m.cancel
	done := m.done
	m.Mu.RUnlock()
	if cancel != nil {
		cancel()
		if done != nil {
			<-done
		}
	}

}

// Archive only complete records, so an interrupted capture cannot leave a half packet in the PCAP.
func (m *Manager) consumeArchive(in io.Reader, disk io.Writer) error {
	r, e := pcapgo.NewReader(in)
	if e != nil {
		return e
	}
	r.SetSnaplen(262144)
	buffered := bufio.NewWriterSize(disk, 1024*1024)
	w := pcapgo.NewWriterNanos(buffered)
	if e = w.WriteFileHeader(262144, r.LinkType()); e != nil {
		return e
	}
	if e = buffered.Flush(); e != nil {
		return e
	}
	m.Mu.Lock()
	if m.ready != nil {
		close(m.ready)
		m.ready = nil
	}
	m.Mu.Unlock()
	var n uint64
	lastFlush := time.Now()
	for {
		b, ci, e := r.ReadPacketData()
		if e != nil {
			flush := buffered.Flush()
			if flush != nil {
				m.Mu.Lock()
				m.stats.StorageFailures++
				m.Mu.Unlock()
				return flush
			}
			if e == io.EOF {
				return nil
			}
			return e
		}
		if e = w.WritePacket(ci, b); e != nil {
			m.Mu.Lock()
			m.stats.StorageFailures++
			m.Mu.Unlock()
			return e
		}
		n++
		m.add(packet.Decode(b, ci, r.LinkType(), n))
		if time.Since(lastFlush) >= time.Second {
			if e = buffered.Flush(); e != nil {
				m.Mu.Lock()
				m.stats.StorageFailures++
				m.Mu.Unlock()
				return e
			}
			lastFlush = time.Now()
		}
	}
}

func (m *Manager) SetContext(channel, group, session string) error {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	if m.closed || m.cancel != nil {
		return fmt.Errorf("capture context cannot change while active")
	}
	m.channel = channel
	m.correlationID = group
	m.vpnSessionID = session
	m.stats.Channel = channel
	m.stats.CorrelationID = group
	m.stats.VPNSessionID = session
	return nil
}

func (m *Manager) Close() { m.Mu.Lock(); m.closed = true; m.Mu.Unlock(); m.Stop() }
