package server

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"medodpi/embedded"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"medodpi/internal/experiment/method01"
	"medodpi/internal/laboratory"
	"medodpi/internal/platform"
	"medodpi/internal/storage"
	"medodpi/internal/vpn"
	"medodpi/internal/vpntransport"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Server struct {
	method01Settings method01.Settings
	method01Mu       sync.Mutex
	method01Last     time.Time
	method01Current  atomic.Pointer[capture.Manager]
	ResearchMux      *http.ServeMux
	keylog           atomic.Value
	keylogMu         sync.RWMutex
	captureMu        sync.Mutex
	requestMu        sync.RWMutex
	closeOnce        sync.Once
	closing          atomic.Bool
	ctx              context.Context
	cancel           context.CancelFunc
	tsharkSlots      chan struct{}

	Root, Token, Host, DevOrigin string
	Store                        *storage.Store
	Capture                      *capture.Manager
	Inner, Outer                 *capture.Manager
	Experiments                  *experiment.Manager
	VPN                          *vpn.Manager
	VPNTransport                 *vpntransport.Runner
	manualProxyMu                sync.Mutex
	manualProxy                  *manualProxySession
	Mux                          *http.ServeMux
	clients                      atomic.Int32
}

func New(root string) (*Server, error) {
	method01Settings, settingsErr := method01.LoadSettings(os.Getenv("MEDODPI_METHOD01_CONFIG"))
	if settingsErr != nil {
		return nil, fmt.Errorf("Method 1 allowlist: %w", settingsErr)
	}
	abs, e := filepath.Abs(root)
	if e != nil {
		return nil, e
	}
	db, e := storage.Open(abs)
	if e != nil {
		return nil, e
	}
	s := &Server{Root: abs, Token: capture.ID() + capture.ID(), Store: db, Mux: http.NewServeMux()}
	s.method01Settings = method01Settings
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.tsharkSlots = make(chan struct{}, 2)
	s.ResearchMux = http.NewServeMux()
	s.Capture = capture.New(abs)
	s.Inner = capture.New(abs)
	s.Outer = capture.New(abs)
	s.Capture.SetContext("primary", "", "")
	s.Inner.SetContext("inner", "", "")
	s.Outer.SetContext("outer", "", "")
	for _, m := range []*capture.Manager{s.Capture, s.Inner, s.Outer} {
		m.OnFile = func(f capture.File) error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return db.PutBatchContext(ctx, []storage.Record{{Kind: "capture", ID: f.ID, Body: f}})
		}
	}
	old, _ := db.List("capture")
	for _, b := range old {
		var f capture.File
		if json.Unmarshal(b, &f) == nil {
			if pathWithinRoot(abs, f.Path) {
				switch f.Channel {
				case "inner":
					s.Inner.Register(f)
				case "outer":
					s.Outer.Register(f)
				default:
					s.Capture.Register(f)
				}
			}
		}
	}
	s.VPN = vpn.New(abs, db)
	s.VPNTransport = vpntransport.New()
	for _, method := range experiment.Methods() {
		if e := db.Put("method", strconv.Itoa(method.ID), method); e != nil {
			db.DB.Close()
			return nil, e
		}
	}
	s.Experiments = experiment.NewManager(abs, db)
	s.Experiments.PathContext = s.VPN.Context
	s.keylog.Store("")
	if id := db.Settings()["tls_keylog"]; len(id) == 24 && !strings.ContainsAny(id, "/\\.") {
		path := filepath.Join(abs, "secrets", "tls", id+".keys")
		if _, e := os.Stat(path); e == nil {
			s.keylog.Store(path)
		}
	}
	if e = s.seedResearch(); e != nil {
		s.Close()
		return nil, e
	}
	s.routes()
	return s, nil
}
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.closing.Store(true)
		s.cancel()
		s.stopManualProxy()
		s.Capture.Close()
		s.Inner.Close()
		s.Outer.Close()
		s.Experiments.Close()
		s.VPN.Close()
		s.VPNTransport.Close()
		s.requestMu.Lock()
		defer s.requestMu.Unlock()
		s.Store.DB.Close()
	})
}
func (s *Server) engine(r *http.Request) *capture.Manager {
	switch r.URL.Query().Get("channel") {
	case "inner":
		return s.Inner
	case "outer":
		return s.Outer
	default:
		return s.Capture
	}
}
func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, e error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": http.StatusText(status), "message": e.Error()}})
}
func body(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		failure(w, 400, fmt.Errorf("invalid request: %w", e))
		return false
	}
	if e := d.Decode(new(any)); e != io.EOF {
		failure(w, 400, fmt.Errorf("request must contain exactly one JSON value"))
		return false
	}
	return true
}
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requestMu.RLock()
		defer s.requestMu.RUnlock()
		if s.closing.Load() {
			failure(w, 503, fmt.Errorf("application is shutting down"))
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		stop := context.AfterFunc(s.ctx, cancel)
		defer stop()
		defer cancel()
		requestBody := r.Body
		stopBody := context.AfterFunc(ctx, func() {
			if requestBody != nil {
				_ = requestBody.Close()
			}
		})
		defer stopBody()
		r = r.WithContext(ctx)
		defer func() {
			if recover() != nil {
				failure(w, 500, fmt.Errorf("request could not be completed"))
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
		host, _, e := net.SplitHostPort(r.Host)
		if e != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			failure(w, 403, fmt.Errorf("localhost Host header required"))
			return
		}
		origin := r.Header.Get("Origin")
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			failure(w, 403, fmt.Errorf("cross-site requests rejected"))
			return
		}
		if origin != "" && origin != "http://"+r.Host && origin != s.DevOrigin {
			failure(w, 403, fmt.Errorf("origin rejected"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/v1/session" && r.URL.Path != "/api/v1/health" {
			cookie, e := r.Cookie("medodpi_session")
			header := r.Header.Get("X-Medo-Token")
			valid := e == nil && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.Token)) == 1
			if !valid && subtle.ConstantTimeCompare([]byte(header), []byte(s.Token)) != 1 {
				failure(w, 401, fmt.Errorf("local session required"))
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(header), []byte(s.Token)) != 1 {
				failure(w, 403, fmt.Errorf("CSRF token required"))
				return
			}
		}
		if ch := r.URL.Query().Get("channel"); ch != "" && ch != "primary" && ch != "inner" && ch != "outer" {
			failure(w, 400, fmt.Errorf("channel must be primary, inner or outer"))
			return
		}
		if id := r.URL.Query().Get("session"); id != "" && id != s.engine(r).Status().FileID {
			failure(w, 409, fmt.Errorf("capture changed; refresh the current view"))
			return
		}
		_, primaryPattern := s.Mux.Handler(r)
		_, researchPattern := s.ResearchMux.Handler(r)
		if researchPattern == "" && (primaryPattern == "/" || primaryPattern == "") && strings.HasPrefix(r.URL.Path, "/api/") {
			allowed := []string{}
			for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
				candidate := r.Clone(r.Context())
				candidate.Method = method
				_, p1 := s.ResearchMux.Handler(candidate)
				_, p2 := s.Mux.Handler(candidate)
				if p1 != "" || (p2 != "" && p2 != "/") {
					allowed = append(allowed, method)
				}
			}
			if len(allowed) > 0 {
				w.Header().Set("Allow", strings.Join(allowed, ", "))
				failure(w, 405, fmt.Errorf("method is not allowed for this endpoint"))
				return
			}
		}
		if researchPattern != "" {
			s.ResearchMux.ServeHTTP(w, r)
			return
		}
		s.Mux.ServeHTTP(w, r)
	})
}
func (s *Server) routes() {
	s.browserRoutes()
	m := s.Mux
	m.HandleFunc("GET /api/v1/session", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "medodpi_session", Value: s.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		respond(w, map[string]string{"Token": s.Token})
	})
	m.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]string{"Status": "ok", "Application": "MedoDPI"})
	})
	info := func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]any{"Name": "MedoDPI", "Version": "0.1.0", "OS": runtime.GOOS, "Arch": runtime.GOARCH, "Go": runtime.Version(), "CaptureBackend": platform.Find("dumpcap"), "TShark": platform.Find("tshark"), "Laboratory": laboratory.Verify(), "LiveCapture": "passive only", "Research": "offline fixtures / explicitly simulated models; live methods not validated", "VPN": "installed-client adapters; changes require confirmation", "DataLocal": true, "Retention": "12,000 packet window; 256 flows; 128 KiB/flow/direction; full capture archived"})
	}
	m.HandleFunc("GET /api/v1/system/info", info)
	m.HandleFunc("GET /api/v1/system/capabilities", info)
	m.HandleFunc("GET /api/v1/system/interfaces", func(w http.ResponseWriter, r *http.Request) {
		v, e := capture.Interfaces()
		if e != nil {
			failure(w, 503, e)
			return
		}
		respond(w, v)
	})
	for _, path := range []string{"status", "stats"} {
		m.HandleFunc("GET /api/v1/capture/"+path, func(w http.ResponseWriter, r *http.Request) { respond(w, s.engine(r).Status()) })
	}
	m.HandleFunc("POST /api/v1/capture/start", func(w http.ResponseWriter, r *http.Request) {
		var c capture.Config
		if !body(w, r, &c) {
			return
		}
		if !s.captureControl(w) {
			return
		}
		defer s.captureMu.Unlock()
		if e := s.engine(r).SetContext(s.channel(r), "", ""); e != nil {
			failure(w, 409, e)
			return
		}
		if e := s.engine(r).Start(c); e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, s.engine(r).Status())
	})
	m.HandleFunc("POST /api/v1/capture/stop", func(w http.ResponseWriter, r *http.Request) {
		if s.engine(r).Status().State != "loading" {
			if !s.captureControl(w) {
				return
			}
			defer s.captureMu.Unlock()
		}
		s.engine(r).Stop()
		respond(w, s.engine(r).Status())
	})
	m.HandleFunc("POST /api/v1/capture/pause", func(w http.ResponseWriter, r *http.Request) {
		s.engine(r).Pause(true)
		respond(w, s.engine(r).Status())
	})
	m.HandleFunc("POST /api/v1/capture/resume", func(w http.ResponseWriter, r *http.Request) {
		s.engine(r).Pause(false)
		respond(w, s.engine(r).Status())
	})
	m.HandleFunc("GET /api/v1/packets", s.packets)
	m.HandleFunc("GET /api/v1/packets/export", s.exportPackets)
	for _, path := range []string{"/packets/{id}", "/packets/{id}/bytes", "/packets/{id}/details"} {
		m.HandleFunc("GET /api/v1"+path, s.packetDetails)
	}
	m.HandleFunc("GET /api/v1/packets/{id}/dissection", s.extendedDissection)
	m.HandleFunc("GET /api/v1/flows", func(w http.ResponseWriter, r *http.Request) { respond(w, s.engine(r).Flows()) })
	for _, path := range []string{"/flows/{id}", "/flows/{id}/tcp-state"} {
		m.HandleFunc("GET /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
			f, _ := s.engine(r).Flow(r.PathValue("id"))
			if f == nil {
				failure(w, 404, fmt.Errorf("flow not retained"))
				return
			}
			respond(w, f)
		})
	}
	m.HandleFunc("GET /api/v1/flows/{id}/stream", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("policy")
		if p != "" && p != "first" && p != "last" {
			failure(w, 400, fmt.Errorf("policy must be first or last"))
			return
		}
		v := s.engine(r).Stream(r.PathValue("id"), p)
		if v == nil {
			failure(w, 404, fmt.Errorf("flow not retained"))
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/flows/{id}/packets", func(w http.ResponseWriter, r *http.Request) {
		if f, _ := s.engine(r).Flow(r.PathValue("id")); f == nil {
			failure(w, 404, fmt.Errorf("flow not retained"))
			return
		}
		respond(w, s.engine(r).FlowPackets(r.PathValue("id")))
	})
	m.HandleFunc("GET /api/v1/files", func(w http.ResponseWriter, r *http.Request) { respond(w, s.engine(r).Files()) })
	m.HandleFunc("POST /api/v1/files/open", s.upload)
	m.HandleFunc("POST /api/v1/files/save", func(w http.ResponseWriter, r *http.Request) { respond(w, s.engine(r).Files()) })
	m.HandleFunc("GET /api/v1/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, ok := s.engine(r).File(r.PathValue("id"))
		if !ok {
			raw, e := s.Store.Get("capture", r.PathValue("id"))
			if e != nil && e != sql.ErrNoRows {
				failure(w, 500, e)
				return
			}
			if e == nil && json.Unmarshal(raw, &f) == nil && (f.Channel == s.channel(r) || (f.Channel == "" && s.channel(r) == "primary")) {
				ok = pathWithinRoot(s.Root, f.Path)
			}
		}
		if !ok {
			failure(w, 404, fmt.Errorf("capture not found"))
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		http.ServeFile(w, r, f.Path)
	})
	m.HandleFunc("GET /api/v1/methods", func(w http.ResponseWriter, r *http.Request) { respond(w, experiment.Methods()) })
	m.HandleFunc("GET /api/v1/methods/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := experiment.MethodByKey(r.PathValue("id"))
		if e != nil {
			failure(w, 404, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/negative-tests", func(w http.ResponseWriter, r *http.Request) { respond(w, experiment.NegativeTests()) })
	m.HandleFunc("GET /api/v1/emulator/profiles", func(w http.ResponseWriter, r *http.Request) {
		respond(w, []map[string]string{{"ID": "strict", "Name": "Checksum + TTL endpoint model", "Evidence": "Simplified model; not an actual OS stack"}, {"ID": "permissive", "Name": "Permissive observer", "Evidence": "Accepts all fixture packets"}, {"ID": "last-arrival", "Name": "Last-arrival overlap policy", "Evidence": "Synthetic reassembly hypothesis"}, {"ID": "packet-budget", "Name": "Nine-packet inspection budget", "Evidence": "Configured hypothesis, not a measured ISP limit"}})
	})
	m.HandleFunc("GET /api/v1/experiments", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.List("experiment")
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/experiments/{id}", func(w http.ResponseWriter, r *http.Request) {
		raw, e := s.Store.Get("experiment", r.PathValue("id"))
		if e == sql.ErrNoRows {
			failure(w, 404, fmt.Errorf("experiment not found"))
			return
		}
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, raw)
	})
	m.HandleFunc("GET /api/v1/experiments/{id}/files/{name}", func(w http.ResponseWriter, r *http.Request) {
		id, name := r.PathValue("id"), r.PathValue("name")
		if name != "baseline.pcap" && name != "experiment.pcap" {
			failure(w, 404, fmt.Errorf("archive not found"))
			return
		}
		raw, err := s.Store.Get("experiment", id)
		if err != nil && err != sql.ErrNoRows {
			failure(w, 500, err)
			return
		}
		if err == nil {
			var x experiment.Result
			if json.Unmarshal(raw, &x) == nil && x.ID == id {
				path := filepath.Join(s.Root, "experiments", fmt.Sprintf("method%02d", x.Method), x.ID, name)
				w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
				http.ServeFile(w, r, path)
				return
			}
		}
		failure(w, 404, fmt.Errorf("experiment not found"))
	})
	m.HandleFunc("POST /api/v1/experiments/plan", func(w http.ResponseWriter, r *http.Request) {
		var c experiment.Config
		if !body(w, r, &c) {
			return
		}
		v, e := experiment.MethodByID(c.Method)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, map[string]any{"Method": v, "Lab": laboratory.Verify(), "Execution": "Offline simulation; does not establish live endpoint behavior"})
	})
	m.HandleFunc("POST /api/v1/experiments/run", func(w http.ResponseWriter, r *http.Request) {
		var c experiment.Config
		if !body(w, r, &c) {
			return
		}
		v, e := s.runExperiment(r.Context(), c)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("POST /api/v1/experiments/cancel", func(w http.ResponseWriter, r *http.Request) {
		// Cancel the experiment manager first, then wait for a manual browser
		// proxy to finish closing its listener, tunnels and capture. Returning
		// before that cleanup made the global STOP button look ineffective while
		// Firefox could still connect to the old proxy.
		s.Experiments.Cancel()
		manual, err := s.stopManualProxyContext(r.Context())
		if err != nil {
			failure(w, http.StatusRequestTimeout, err)
			return
		}
		if err := s.Experiments.CancelAndWait(r.Context()); err != nil {
			failure(w, http.StatusRequestTimeout, err)
			return
		}
		state := "IDLE"
		if manual != nil {
			state = manual.snapshot()["State"].(string)
		}
		respond(w, map[string]any{"Cancelled": true, "State": state})
	})
	for _, action := range []string{"status", "verify"} {
		m.HandleFunc("GET /api/v1/laboratory/"+action, func(w http.ResponseWriter, r *http.Request) { respond(w, laboratory.Verify()) })
	}
	m.HandleFunc("POST /api/v1/laboratory/verify", func(w http.ResponseWriter, r *http.Request) { respond(w, laboratory.Verify()) })
	for _, action := range []string{"setup", "cleanup"} {
		m.HandleFunc("POST /api/v1/laboratory/"+action, func(w http.ResponseWriter, r *http.Request) {
			failure(w, 501, fmt.Errorf("run the narrowly scoped Linux helper separately: sudo bash lab/%s.sh; the browser service does not elevate itself", r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]))
		})
	}
	for _, kind := range []string{"protocols", "conversations", "endpoints", "tcp", "dns", "tls", "traffic"} {
		m.HandleFunc("GET /api/v1/statistics/"+kind, func(w http.ResponseWriter, r *http.Request) {
			engine := s.engine(r)
			switch r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] {
			case "traffic":
				respond(w, engine.Traffic())
			case "conversations", "tcp":
				respond(w, engine.Flows())
			case "protocols":
				respond(w, engine.Status().Protocols)
			default:
				rows, _, _ := engine.Packets("", 0, 0, 2000)
				respond(w, map[string]any{"Coverage": "retained packet window only", "Packets": rows})
			}
		})
	}
	m.HandleFunc("GET /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		values := s.Store.Settings()
		delete(values, "tls_keylog")
		respond(w, values)
	})
	m.HandleFunc("POST /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		var v map[string]string
		if !body(w, r, &v) {
			return
		}
		if len(v) > 40 {
			failure(w, 400, fmt.Errorf("too many preferences"))
			return
		}
		for k, value := range v {
			if k != "theme" && k != "refresh" && k != "reassembly" {
				failure(w, 400, fmt.Errorf("unsupported preference"))
				return
			}
			valid := (k == "theme" && (value == "dark" || value == "light")) || (k == "reassembly" && (value == "first" || value == "last"))
			if k == "refresh" {
				n, e := strconv.Atoi(value)
				valid = e == nil && n >= 250 && n <= 60000
			}
			if !valid {
				failure(w, 400, fmt.Errorf("invalid value for %s", k))
				return
			}
		}
		if e := s.Store.SaveSettings(v); e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/reports/export", s.report)
	s.researchRoutes()
	s.method01Routes()
	s.vpnRoutes()
	s.tlsRoutes()
	for _, event := range []string{"packets", "capture", "flows", "experiments", "vpn"} {
		m.HandleFunc("GET /api/v1/events/"+event, s.events)
	}
	assets, _ := fs.Sub(embedded.Assets, "frontend")
	static := http.FileServer(http.FS(assets))
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			failure(w, 404, fmt.Errorf("endpoint not found"))
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" {
			if f, e := assets.Open(name); e == nil {
				f.Close()
				static.ServeHTTP(w, r)
				return
			}
		}
		b, e := fs.ReadFile(assets, "index.html")
		if e != nil {
			failure(w, 503, fmt.Errorf("frontend not built"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
}
func (s *Server) packets(w http.ResponseWriter, r *http.Request) {
	if b := r.URL.Query().Get("backend"); b != "" && b != "native" && b != "tshark" {
		failure(w, 400, fmt.Errorf("unknown filter backend"))
		return
	}
	after, offset, limit, descending, e := pagination(r)
	if e != nil {
		failure(w, 400, e)
		return
	}
	if r.URL.Query().Get("backend") == "tshark" {
		s.tsharkPackets(w, r)
		return
	}
	q := r.URL.Query()
	rows, count, e := s.engine(r).PacketsOrder(q.Get("filter"), after, offset, limit, descending)
	if e != nil {
		failure(w, 400, e)
		return
	}
	respond(w, map[string]any{"Packets": rows, "Matching": count, "Retained": s.engine(r).Status().Retained, "Coverage": "retained window; complete capture is archived on disk"})
}
func (s *Server) packetDetails(w http.ResponseWriter, r *http.Request) {
	id, e := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if e != nil {
		failure(w, 400, e)
		return
	}
	p := s.engine(r).Packet(id)
	if p == nil {
		failure(w, 404, fmt.Errorf("packet no longer retained; reopen its archived capture"))
		return
	}
	respond(w, map[string]any{"Packet": p, "Fields": p.Fields, "Hex": hex.EncodeToString(p.Raw), "CaptureLength": len(p.Raw)})
}
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.captureControl(w) {
		return
	}
	defer s.captureMu.Unlock()
	engine := s.engine(r)
	state := engine.Status().State
	if state == "capturing" || state == "loading" {
		failure(w, 409, fmt.Errorf("stop the current session first"))
		return
	}
	name := filepath.Base(r.URL.Query().Get("name"))
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".pcap" && ext != ".pcapng" && ext != ".cap" {
		failure(w, 400, fmt.Errorf("upload a PCAP or PCAPNG file"))
		return
	}
	dir := filepath.Join(s.Root, "captures", "imported")
	if e := os.MkdirAll(dir, 0700); e != nil {
		failure(w, 500, e)
		return
	}
	path := filepath.Join(dir, capture.ID()+ext)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		failure(w, 500, e)
		return
	}
	_, e = io.Copy(f, http.MaxBytesReader(w, r.Body, 512<<20))
	ce := f.Close()
	if e != nil || ce != nil {
		os.Remove(path)
		failure(w, 400, fmt.Errorf("capture upload failed or exceeds 512 MiB"))
		return
	}
	// Imported analyzer data starts a new observation context. A previous live
	// test or paired VPN capture must not become this file's attribution. Restore
	// the original context on failure along with ImportContext's packet state.
	previous := engine.Status()
	if e = engine.SetContext(s.channel(r), "", ""); e != nil {
		os.Remove(path)
		failure(w, 409, e)
		return
	}
	if e = engine.ImportContext(r.Context(), path, name); e != nil {
		_ = engine.SetContext(previous.Channel, previous.CorrelationID, previous.VPNSessionID)
		os.Remove(path)
		failure(w, 400, e)
		return
	}
	respond(w, engine.Status())
}

func pathWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	if f := r.URL.Query().Get("format"); f != "" && f != "json" && f != "csv" {
		failure(w, 400, fmt.Errorf("unsupported report format"))
		return
	}
	m := s.engine(r)
	w.Header().Set("Content-Disposition", "attachment; filename=medodpi-report."+map[bool]string{true: "csv", false: "json"}[r.URL.Query().Get("format") == "csv"])
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		c := csv.NewWriter(w)
		defer c.Flush()
		c.Write([]string{"flow_id", "client", "server", "transport", "inferred_state", "packets", "bytes"})
		for _, f := range m.Flows() {
			c.Write([]string{f.ID, f.Client, f.Server, f.Transport, f.State, strconv.FormatUint(f.Packets, 10), strconv.FormatUint(f.Bytes, 10)})
		}
		return
	}
	ex, _ := s.Store.List("experiment")
	respond(w, map[string]any{"Created": time.Now().UTC(), "Evidence": "Packets observed; TCP state inferred; research results explicitly simulated", "Statistics": m.Status(), "Flows": m.Flows(), "Experiments": ex})
}
func (s *Server) channel(r *http.Request) string {
	ch := r.URL.Query().Get("channel")
	if ch == "" {
		return "primary"
	}
	return ch
}
func (s *Server) captureControl(w http.ResponseWriter) bool {
	if !s.captureMu.TryLock() {
		failure(w, 409, fmt.Errorf("another capture operation is active"))
		return false
	}
	return true
}
func pagination(r *http.Request) (after uint64, offset, limit int, descending bool, err error) {
	q := r.URL.Query()
	limit = 500
	if v := q.Get("after"); v != "" {
		after, err = strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, 0, 0, false, fmt.Errorf("invalid after cursor")
		}
	}
	if v := q.Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil || offset < 0 {
			return 0, 0, 0, false, fmt.Errorf("offset must be nonnegative")
		}
	}
	if v := q.Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil || limit < 1 || limit > 2000 {
			return 0, 0, 0, false, fmt.Errorf("limit must be between 1 and 2000")
		}
	}
	order := q.Get("order")
	if order != "" && order != "asc" && order != "desc" {
		return 0, 0, 0, false, fmt.Errorf("order must be asc or desc")
	}
	descending = order == "desc"
	return
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	if s.clients.Add(1) > 8 {
		s.clients.Add(-1)
		failure(w, 429, fmt.Errorf("SSE connection limit"))
		return
	}
	defer s.clients.Add(-1)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(value string) bool {
		_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, e := io.WriteString(w, value); e != nil {
			return false
		}
		return controller.Flush() == nil
	}
	defer controller.SetWriteDeadline(time.Time{})
	if !write("retry: 1500\n\n") {
		return
	}
	kind := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	engine := s.engine(r)
	session, cursor, _ := strings.Cut(r.Header.Get("Last-Event-ID"), ":")
	last, _ := strconv.ParseUint(cursor, 10, 64)
	if session == "-" {
		session = ""
	}
	var event uint64
	send := func() bool {
		var value any
		event++
		id := strconv.FormatUint(event, 10)
		switch kind {
		case "packets":
			rows, status, pending, reset := engine.PacketBatch(session, last, 500)
			if reset {
				last = 0
			}
			session = status.FileID
			missed := uint64(0)
			if len(rows) > 0 {
				if rows[0].Number > last+1 {
					missed = rows[0].Number - last - 1
				}
				last = rows[len(rows)-1].Number
			}
			value = map[string]any{"Packets": rows, "Pending": pending, "Missed": missed, "Reset": reset, "Statistics": status}
			prefix := session
			if prefix == "" {
				prefix = "-"
			}
			id = prefix + ":" + strconv.FormatUint(last, 10)
		case "flows":
			value = engine.Flows()
		case "experiments":
			progress := s.Experiments.Status()
			progress["Capture"] = s.Capture.Status()
			value = progress
		case "vpn":
			value = map[string]any{"Providers": s.VPN.Providers(), "ObservedAt": time.Now().UTC(), "Note": "Refresh inventory for current process/route observations"}
		default:
			value = engine.Status()
		}
		b, e := json.Marshal(value)
		if e != nil {
			return false
		}
		return write(fmt.Sprintf("id: %s\nevent: update\ndata: %s\n\n", id, b))
	}
	if !send() {
		return
	}
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	heart := time.NewTicker(15 * time.Second)
	defer heart.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-heart.C:
			if !write(": heartbeat\n\n") {
				return
			}
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}
func (s *Server) Serve(ctx context.Context, address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	servingDone := make(chan struct{})
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		select {
		case <-ctx.Done():
		case <-s.ctx.Done():
		case <-servingDone:
			return
		}
		s.cancel() // Close SSE streams and cancel in-flight operations before draining HTTP.
		stop, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if srv.Shutdown(stop) != nil {
			_ = srv.Close()
		}
	}()
	err = srv.Serve(listener)
	close(servingDone)
	<-shutdownDone
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
