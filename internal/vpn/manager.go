package vpn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"medodpi/internal/capture"
	"medodpi/internal/platform"
	"medodpi/internal/storage"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	Mu             sync.Mutex
	opMu           sync.Mutex
	closed         bool
	findExecutable func(string) string
	makeCommand    func(context.Context, string, ...string) *exec.Cmd
	stopCommand    func(*exec.Cmd) error
	Root           string
	Store          *storage.Store
	adapters       map[string]Adapter
	profiles       map[string]Profile
	sessions       map[string]*Session
	commands       map[string]*exec.Cmd
}

func New(root string, s *storage.Store) *Manager {
	m := &Manager{Root: root, Store: s, adapters: map[string]Adapter{}, profiles: map[string]Profile{}, sessions: map[string]*Session{}, commands: map[string]*exec.Cmd{}}
	m.findExecutable = platform.Find
	m.makeCommand = platform.Command
	m.stopCommand = stopProcess
	for _, a := range []Adapter{wireguard(), openvpn(), xray(), v2ray(), singbox(), v2rayn()} {
		m.adapters[a.Descriptor().ID] = a
	}
	rows, _ := s.List("vpn_profile")
	for _, b := range rows {
		var p Profile
		if json.Unmarshal(b, &p) == nil && m.adapters[p.Provider] != nil && p.File == filepath.Base(p.File) && strings.HasPrefix(p.File, "md") {
			m.profiles[p.ID] = p
		}
	}
	return m
}
func (m *Manager) Providers() []Provider {
	out := []Provider{}
	for _, id := range []string{"wireguard", "openvpn", "xray", "v2ray", "v2rayn", "singbox"} {
		p := m.adapters[id].Descriptor()
		p.Installed = m.findExecutable(p.Binary) != ""
		p.CanConnect = p.CanConnect && p.Installed
		p.Version = "not queried"
		out = append(out, p)
	}
	return out
}
func (m *Manager) Instances() []Instance {
	out := processes()
	out = append(out, wireguardPeers()...)
	m.Mu.Lock()
	defer m.Mu.Unlock()
	for _, s := range m.sessions {
		if active(s.State) {
			out = append(out, Instance{ID: s.ID, Provider: s.Provider, PID: s.PID, State: s.State, Managed: true, Evidence: "MedoDPI-managed process; actual tunnel connectivity must be verified independently"})
		}
	}
	return out
}
func (m *Manager) Profiles() []Profile {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	out := []Profile{}
	for _, p := range m.profiles {
		x := p
		x.File = ""
		out = append(out, x)
	}
	return out
}
func (m *Manager) Import(provider, name, content string) (Profile, error) {
	if !m.opMu.TryLock() {
		return Profile{}, fmt.Errorf("a VPN change is in progress")
	}
	defer m.opMu.Unlock()
	m.Mu.Lock()
	closed := m.closed
	m.Mu.Unlock()
	if closed {
		return Profile{}, fmt.Errorf("VPN manager is shutting down")
	}
	a := m.adapters[provider]
	if a == nil {
		return Profile{}, fmt.Errorf("unknown provider")
	}
	if !validName.MatchString(name) || len(content) > 1024*1024 {
		return Profile{}, fmt.Errorf("invalid name or profile exceeds 1 MiB")
	}
	if e := a.Validate([]byte(content)); e != nil {
		return Profile{}, e
	}
	id := capture.ID()
	dir := filepath.Join(m.Root, "vpn", "profiles")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return Profile{}, e
	}
	if e := protect(dir); e != nil {
		return Profile{}, fmt.Errorf("secure profile directory permissions unavailable: %w", e)
	}
	path := filepath.Join(dir, "md"+id[:10]+a.Extension())
	if e := os.WriteFile(path, []byte(content), 0600); e != nil {
		return Profile{}, e
	}
	if e := protect(path); e != nil {
		os.Remove(path)
		return Profile{}, fmt.Errorf("secure profile permissions unavailable; import refused: %w", e)
	}
	p := Profile{ID: id, Name: name, Provider: provider, Mode: a.Descriptor().Mode, File: filepath.Base(path), Created: time.Now().UTC().Format(time.RFC3339)}
	if e := m.Store.Put("vpn_profile", id, p); e != nil {
		os.Remove(path)
		return Profile{}, e
	}
	m.Mu.Lock()
	m.profiles[id] = p
	m.Mu.Unlock()
	public := p
	public.File = ""
	return public, nil
}
func active(state string) bool {
	return state == "STARTING" || state == "STARTED" || state == "PROCESS_RUNNING" || state == "STOP_REQUESTED"
}
func (m *Manager) Connect(profileID string, confirmed bool) (*Session, error) {
	if !confirmed {
		return nil, fmt.Errorf("explicit user confirmation required")
	}
	if !m.opMu.TryLock() {
		return nil, fmt.Errorf("a VPN change is in progress")
	}
	defer m.opMu.Unlock()
	m.Mu.Lock()
	if m.closed {
		m.Mu.Unlock()
		return nil, fmt.Errorf("VPN manager is shutting down")
	}
	p, ok := m.profiles[profileID]
	if !ok {
		m.Mu.Unlock()
		return nil, fmt.Errorf("profile not found")
	}
	for _, s := range m.sessions {
		if s.ProfileID == profileID && active(s.State) {
			m.Mu.Unlock()
			return nil, fmt.Errorf("profile already has an active or stopping managed session")
		}
	}
	a := m.adapters[p.Provider]
	m.Mu.Unlock()
	if a == nil || !a.Descriptor().CanConnect {
		return nil, fmt.Errorf("provider does not expose supported lifecycle controls")
	}
	exe := m.findExecutable(a.Descriptor().Binary)
	if exe == "" {
		return nil, fmt.Errorf("provider is not installed")
	}
	path := filepath.Join(m.Root, "vpn", "profiles", filepath.Base(p.File))
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return nil, fmt.Errorf("protected profile file is missing, linked, or invalid")
	}
	content, e := os.ReadFile(path)
	if e != nil {
		return nil, fmt.Errorf("protected profile could not be read")
	}
	if e = a.Validate(content); e != nil {
		return nil, fmt.Errorf("profile no longer passes validation: %w", e)
	}
	args, e := a.Args(path)
	if e != nil {
		return nil, e
	}
	session := &Session{ID: capture.ID(), Provider: p.Provider, ProfileID: p.ID, Started: time.Now().UTC().Format(time.RFC3339Nano), State: "STARTING"}
	m.Mu.Lock()
	if e = m.Store.Put("vpn_session", session.ID, *session); e != nil {
		m.Mu.Unlock()
		return nil, e
	}
	m.sessions[session.ID] = session
	m.Mu.Unlock()
	failed := func(reason string) {
		m.Mu.Lock()
		session.State = "FAILED"
		session.Error = reason
		session.Ended = time.Now().UTC().Format(time.RFC3339Nano)
		if !m.closed {
			m.Store.Put("vpn_session", session.ID, *session)
		}
		m.Mu.Unlock()
	}
	if p.Provider == "wireguard" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := m.makeCommand(ctx, exe, args...)
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if e = cmd.Run(); e != nil {
			failed("native WireGuard start failed; inspect permissions in its native client")
			return nil, fmt.Errorf("WireGuard start failed; check native client permissions; no automatic elevation")
		}
		m.Mu.Lock()
		session.State = "STARTED"
		copy := *session
		e = m.Store.Put("vpn_session", session.ID, copy)
		m.Mu.Unlock()
		return &copy, e
	}
	cmd := m.makeCommand(context.Background(), exe, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		failed("provider could not start")
		return nil, fmt.Errorf("provider could not start: %w", e)
	}
	m.Mu.Lock()
	session.PID = cmd.Process.Pid
	session.State = "PROCESS_RUNNING"
	m.commands[session.ID] = cmd
	copy := *session
	e = m.Store.Put("vpn_session", session.ID, copy)
	m.Mu.Unlock()
	go func() {
		waitErr := cmd.Wait()
		m.Mu.Lock()
		defer m.Mu.Unlock()
		session.State = "EXITED"
		session.Ended = time.Now().UTC().Format(time.RFC3339Nano)
		if waitErr != nil {
			session.Error = "provider process exited unsuccessfully; credential-bearing output is not logged"
		}
		delete(m.commands, session.ID)
		if !m.closed {
			if err := m.Store.Put("vpn_session", session.ID, *session); err != nil {
				session.Error = "session result could not be persisted"
			}
		}
	}()
	if e != nil {
		return &copy, fmt.Errorf("provider started, but session metadata could not be saved; session %s remains managed", copy.ID)
	}
	return &copy, nil
}
func (m *Manager) Disconnect(id string, confirmed bool) error {
	if !confirmed {
		return fmt.Errorf("explicit user confirmation required")
	}
	if !m.opMu.TryLock() {
		return fmt.Errorf("a VPN change is in progress")
	}
	defer m.opMu.Unlock()
	m.Mu.Lock()
	s, ok := m.sessions[id]
	if m.closed || !ok {
		m.Mu.Unlock()
		return fmt.Errorf("only active sessions started by this MedoDPI manager can be stopped")
	}
	if s.State != "STARTED" && s.State != "PROCESS_RUNNING" {
		m.Mu.Unlock()
		return fmt.Errorf("session is already stopped or stopping")
	}
	p := m.profiles[s.ProfileID]
	cmd := m.commands[id]
	provider := s.Provider
	m.Mu.Unlock()
	if provider == "wireguard" {
		a := m.adapters[provider]
		args := []string{"down", filepath.Join(m.Root, "vpn", "profiles", filepath.Base(p.File))}
		if runtime.GOOS == "windows" {
			args = []string{"/uninstalltunnelservice", strings.TrimSuffix(p.File, filepath.Ext(p.File))}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c := m.makeCommand(ctx, m.findExecutable(a.Descriptor().Binary), args...)
		c.Stdout = io.Discard
		c.Stderr = io.Discard
		if e := c.Run(); e != nil {
			return fmt.Errorf("native disconnect failed; inspect provider permissions")
		}
		m.Mu.Lock()
		s.State = "STOPPED"
		s.Ended = time.Now().UTC().Format(time.RFC3339Nano)
		e := m.Store.Put("vpn_session", id, *s)
		m.Mu.Unlock()
		return e
	}
	m.Mu.Lock()
	defer m.Mu.Unlock()
	if s.State != "PROCESS_RUNNING" || cmd == nil || cmd.Process == nil {
		return fmt.Errorf("managed process is no longer available")
	}
	if e := m.stopCommand(cmd); e != nil {
		return e
	}
	s.State = "STOP_REQUESTED"
	return m.Store.Put("vpn_session", id, *s)
}
func (m *Manager) Remove(id string, confirmed bool) error {
	if !confirmed {
		return fmt.Errorf("explicit confirmation required")
	}
	if !m.opMu.TryLock() {
		return fmt.Errorf("a VPN change is in progress")
	}
	defer m.opMu.Unlock()
	m.Mu.Lock()
	defer m.Mu.Unlock()
	if m.closed {
		return fmt.Errorf("VPN manager is shutting down")
	}
	p, ok := m.profiles[id]
	if !ok {
		return fmt.Errorf("profile not found")
	}
	for _, s := range m.sessions {
		if s.ProfileID == id && active(s.State) {
			return fmt.Errorf("wait for the managed session to exit before removing its profile")
		}
	}
	path := filepath.Join(m.Root, "vpn", "profiles", filepath.Base(p.File))
	tomb := path + ".removing"
	if e := os.Rename(path, tomb); e != nil {
		return e
	}
	if e := m.Store.Delete("vpn_profile", id); e != nil {
		os.Rename(tomb, path)
		return e
	}
	delete(m.profiles, id)
	if e := os.Remove(tomb); e != nil {
		return fmt.Errorf("profile reference removed; protected temporary copy could not be deleted")
	}
	return nil
}

// Close deliberately leaves user-confirmed VPN connections alone. It stops
// accepting controls and prevents exit observers writing to a closed database.
func (m *Manager) Close() {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.Mu.Lock()
	m.closed = true
	m.Mu.Unlock()
}
func (m *Manager) Context() any {
	return map[string]any{"ObservedAt": time.Now().UTC(), "Providers": m.Providers(), "Evidence": "VPN presence does not prove the route used by an experiment; laboratory traffic remains isolated"}
}
