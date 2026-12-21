package server

import (
	"fmt"
	"medodpi/internal/capture"
	"net/http"
	"time"
)

func (s *Server) vpnCaptureRoutes() {
	s.Mux.HandleFunc("GET /api/v1/vpn/capture/status", func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]any{"Inner": s.Inner.Status(), "Outer": s.Outer.Status(), "Evidence": "User-assigned observation layers; independently verify tunnel and physical interfaces"})
	})
	s.Mux.HandleFunc("POST /api/v1/vpn/capture/start", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			InnerInterface, OuterInterface, SessionID, Filter string
			Duration                                          int
			Confirmed                                         bool
		}
		if !body(w, r, &v) {
			return
		}
		if !v.Confirmed {
			failure(w, 400, fmt.Errorf("explicit capture confirmation required"))
			return
		}
		if v.InnerInterface == v.OuterInterface || v.InnerInterface == "" || v.OuterInterface == "" {
			failure(w, 400, fmt.Errorf("select two distinct observed interfaces"))
			return
		}
		if !s.captureControl(w) {
			return
		}
		defer s.captureMu.Unlock()
		for _, m := range []*capture.Manager{s.Inner, s.Outer} {
			st := m.Status().State
			if st == "capturing" || st == "loading" {
				failure(w, 409, fmt.Errorf("stop the existing inner/outer capture before starting a pair"))
				return
			}
		}
		if v.SessionID != "" {
			found := false
			for _, instance := range s.VPN.Instances() {
				if instance.ID == v.SessionID {
					found = true
				}
			}
			if !found {
				failure(w, 400, fmt.Errorf("VPN instance was not observed; refresh discovery"))
				return
			}
		}
		id := capture.ID()
		if e := s.Inner.SetContext("inner", id, v.SessionID); e != nil {
			failure(w, 409, e)
			return
		}
		if e := s.Outer.SetContext("outer", id, v.SessionID); e != nil {
			failure(w, 409, e)
			return
		}
		cfg := capture.Config{Interface: v.InnerInterface, Filter: v.Filter, Duration: v.Duration, Snaplen: 65535, BufferMB: 16}
		if e := s.Inner.Start(cfg); e != nil {
			failure(w, 400, e)
			return
		}
		cfg.Interface = v.OuterInterface
		if e := s.Outer.Start(cfg); e != nil {
			s.Inner.Stop()
			failure(w, 400, e)
			return
		}
		record := map[string]any{"ID": id, "ObservedInstance": v.SessionID, "Started": time.Now().UTC(), "Inner": s.Inner.Status(), "Outer": s.Outer.Status(), "Evidence": "Shared correlation ID and timestamps, not packet-content equivalence or proof of routing"}
		if e := s.Store.Put("vpn_capture", id, record); e != nil {
			s.Inner.Stop()
			s.Outer.Stop()
			failure(w, 500, e)
			return
		}
		respond(w, record)
	})
	s.Mux.HandleFunc("POST /api/v1/vpn/capture/stop", func(w http.ResponseWriter, r *http.Request) {
		var v struct{ Confirmed bool }
		if !body(w, r, &v) {
			return
		}
		if !v.Confirmed {
			failure(w, 400, fmt.Errorf("explicit confirmation required"))
			return
		}
		if !s.captureControl(w) {
			return
		}
		defer s.captureMu.Unlock()
		s.Inner.Stop()
		s.Outer.Stop()
		respond(w, map[string]any{"Inner": s.Inner.Status(), "Outer": s.Outer.Status()})
	})
}
