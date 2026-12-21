package server

import (
	"database/sql"
	"errors"
	"fmt"
	"medodpi/internal/vpn"
	"medodpi/internal/vpntransport"
	"net"
	"net/http"
	"time"
)

func (s *Server) vpnRoutes() {
	m := s.Mux
	s.vpnCaptureRoutes()
	m.HandleFunc("GET /api/v1/vpn/transport/status", func(w http.ResponseWriter, r *http.Request) { respond(w, s.VPNTransport.Status()) })
	m.HandleFunc("POST /api/v1/vpn/transport/start", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method, Variant, Port, DurationSeconds int
			Target                                 string
			DecoySNI                               string
			Confirmed                              bool
		}
		if !body(w, r, &request) {
			return
		}
		status, err := s.VPNTransport.Start(s.ctx, vpntransport.Config{
			Method: request.Method, Variant: request.Variant, Target: request.Target, Port: request.Port,
			DecoySNI: request.DecoySNI,
			Duration: time.Duration(request.DurationSeconds) * time.Second, Confirmed: request.Confirmed,
		})
		if err != nil {
			failure(w, 400, err)
			return
		}
		respond(w, status)
	})
	m.HandleFunc("POST /api/v1/vpn/transport/stop", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Confirmed bool }
		if !body(w, r, &request) {
			return
		}
		if !request.Confirmed {
			failure(w, 400, fmt.Errorf("explicitly confirm stopping the outer transport experiment"))
			return
		}
		respond(w, s.VPNTransport.Stop())
	})
	m.HandleFunc("GET /api/v1/vpn/providers", func(w http.ResponseWriter, r *http.Request) { respond(w, s.VPN.Providers()) })
	m.HandleFunc("GET /api/v1/vpn/instances", func(w http.ResponseWriter, r *http.Request) { respond(w, s.VPN.Instances()) })
	m.HandleFunc("GET /api/v1/vpn/interfaces", func(w http.ResponseWriter, r *http.Request) { respond(w, vpn.Interfaces()) })
	m.HandleFunc("GET /api/v1/vpn/routes", func(w http.ResponseWriter, r *http.Request) {
		v, e := vpn.Routes()
		if e != nil {
			failure(w, 503, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/vpn/route-lookup", func(w http.ResponseWriter, r *http.Request) {
		v, e := vpn.LookupDestinationRoute(r.URL.Query().Get("target"))
		if errors.Is(e, vpn.ErrInvalidRouteTarget) {
			failure(w, 400, e)
			return
		}
		if errors.Is(e, vpn.ErrRouteLookupUnsupported) {
			failure(w, 501, e)
			return
		}
		if e != nil {
			failure(w, 503, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/vpn/status", func(w http.ResponseWriter, r *http.Request) {
		routes, e := vpn.Routes()
		note := ""
		if e != nil {
			note = e.Error()
		}
		respond(w, map[string]any{"ObservedAt": time.Now().UTC(), "Providers": s.VPN.Providers(), "Instances": s.VPN.Instances(), "Interfaces": vpn.Interfaces(), "Routes": routes, "RouteError": note, "Evidence": "Process, interface and routing observations are separate; unknown connectivity is not labeled connected"})
	})
	m.HandleFunc("GET /api/v1/vpn/proxies", func(w http.ResponseWriter, r *http.Request) { respond(w, vpn.Proxies()) })
	m.HandleFunc("GET /api/v1/vpn/statistics", func(w http.ResponseWriter, r *http.Request) { respond(w, s.VPN.Instances()) })
	m.HandleFunc("GET /api/v1/vpn/profiles", func(w http.ResponseWriter, r *http.Request) { respond(w, s.VPN.Profiles()) })
	m.HandleFunc("POST /api/v1/vpn/profiles/import", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Provider, Name, Content string
			Confirmed               bool
		}
		if !body(w, r, &v) {
			return
		}
		if !v.Confirmed {
			failure(w, 400, fmt.Errorf("confirm protected local storage of this profile"))
			return
		}
		p, e := s.VPN.Import(v.Provider, v.Name, v.Content)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, p)
	})
	m.HandleFunc("POST /api/v1/vpn/profiles/remove", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			ProfileID string
			Confirmed bool
		}
		if !body(w, r, &v) {
			return
		}
		if e := s.VPN.Remove(v.ProfileID, v.Confirmed); e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, map[string]bool{"Removed": true})
	})
	m.HandleFunc("POST /api/v1/vpn/connect", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			ProfileID string
			Confirmed bool
		}
		if !body(w, r, &v) {
			return
		}
		x, e := s.VPN.Connect(v.ProfileID, v.Confirmed)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, x)
	})
	m.HandleFunc("POST /api/v1/vpn/disconnect", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			InstanceID string
			Confirmed  bool
		}
		if !body(w, r, &v) {
			return
		}
		if e := s.VPN.Disconnect(v.InstanceID, v.Confirmed); e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, map[string]bool{"Disconnected": true})
	})
	m.HandleFunc("POST /api/v1/vpn/reconnect", func(w http.ResponseWriter, r *http.Request) {
		failure(w, 501, fmt.Errorf("use explicit disconnect followed by connect after verifying restored routes; automatic reconnect is not validated"))
	})
	m.HandleFunc("GET /api/v1/vpn/sessions", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.List("vpn_session")
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, v)
	})
	m.HandleFunc("GET /api/v1/vpn/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		raw, e := s.Store.Get("vpn_session", r.PathValue("id"))
		if e == sql.ErrNoRows {
			failure(w, 404, fmt.Errorf("VPN session not found"))
			return
		}
		if e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, raw)
	})
	m.HandleFunc("GET /api/v1/vpn/traffic-paths", func(w http.ResponseWriter, r *http.Request) {
		routes, e := vpn.Routes()
		if e != nil {
			failure(w, 503, e)
			return
		}
		interfaces, instances := vpn.Interfaces(), s.VPN.Instances()
		out := []any{}
		for _, f := range s.engine(r).Flows() {
			ip, _, _ := net.SplitHostPort(f.Server)
			out = append(out, map[string]any{"FlowID": f.ID, "Path": vpn.ObservePath(ip, s.engine(r).Status().Interface, routes, interfaces, instances)})
		}
		respond(w, out)
	})
	m.HandleFunc("GET /api/v1/vpn/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]any{"Providers": s.VPN.Providers(), "Secrets": "Protected local profile files; no credentials in SQLite/API/events; no OS keychain integration yet", "Android": "Not controllable from desktop; companion protocol design only", "ProductionTunnelExperiments": "disabled", "Control": "Only confirmed, explicitly MedoDPI-managed sessions; provider/OS limitations apply"})
	})
}
