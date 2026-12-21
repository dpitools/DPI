package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/capture"
	"medodpi/internal/experiment/method01"
)

func (s *Server) method01File(ctx context.Context, id string) (method01.CaptureReport, error) {
	var file capture.File
	raw, e := s.Store.Get("capture", id)
	if e == nil {
		e = json.Unmarshal(raw, &file)
	} else {
		var ok bool
		file, ok = s.Capture.File(id)
		if ok {
			e = nil
		}
	}
	if e != nil || file.Path == "" {
		return method01.CaptureReport{}, fmt.Errorf("capture not found")
	}
	if !pathWithinRoot(s.Root, file.Path) {
		return method01.CaptureReport{}, fmt.Errorf("capture outside data directory")
	}
	if e = capture.ValidateFileContext(ctx, file.Path); e != nil {
		return method01.CaptureReport{}, e
	}
	f, e := os.Open(file.Path)
	if e != nil {
		return method01.CaptureReport{}, e
	}
	defer f.Close()
	return method01.Analyze(ctx, f, 4000)
}
func (s *Server) method01Routes() {
	s.Mux.HandleFunc("GET /api/v1/method01/config", func(w http.ResponseWriter, r *http.Request) { respond(w, s.method01Settings) })
	s.Mux.HandleFunc("GET /api/v1/method01/status", func(w http.ResponseWriter, r *http.Request) {
		if m := s.method01Current.Load(); m != nil {
			respond(w, map[string]any{"Running": true, "Capture": m.Status()})
		} else {
			respond(w, map[string]any{"Running": false})
		}
	})
	s.Mux.HandleFunc("POST /api/v1/method01/live", func(w http.ResponseWriter, r *http.Request) {
		var request method01.LiveRequest
		if !body(w, r, &request) {
			return
		}
		if _, e := s.method01Settings.Resolve(request); e != nil {
			failure(w, 400, e)
			return
		}
		if !s.method01Mu.TryLock() {
			failure(w, 409, fmt.Errorf("a Method 1 live test is already running"))
			return
		}
		defer s.method01Mu.Unlock()
		if time.Since(s.method01Last) < 5*time.Second {
			failure(w, 429, fmt.Errorf("wait at least five seconds between Method 1 tests"))
			return
		}
		s.method01Last = time.Now()
		m := capture.New(s.Root)
		m.OnFile = func(f capture.File) error { return s.Store.Put("capture", f.ID, f) }
		s.method01Current.Store(m)
		defer s.method01Current.Store(nil)
		defer m.Close()
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		report, e := method01.RunLive(ctx, capture.ID(), s.method01Settings, request, m)
		if report == nil {
			failure(w, 400, e)
			return
		}
		if e != nil {
			report.Error = e.Error()
		}
		if f, ok := m.File(report.ClientCaptureID); ok {
			s.Capture.Register(f)
			file, e := os.Open(f.Path)
			if e == nil {
				h := sha256.New()
				_, e = io.Copy(h, file)
				ce := file.Close()
				if e == nil && ce == nil {
					report.ClientCaptureSHA256 = hex.EncodeToString(h.Sum(nil))
				} else {
					report.CaptureError = "capture hash failed"
				}
			} else {
				report.CaptureError = e.Error()
			}
		}
		if e = s.Store.Put("method01_live", report.ID, report); e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, report)
	})
	s.Mux.HandleFunc("GET /api/v1/method01/runs", func(w http.ResponseWriter, r *http.Request) {
		rows, e := s.Store.List("method01_live")
		if e != nil {
			failure(w, 500, e)
			return
		}
		out := []json.RawMessage{}
		for _, row := range rows {
			out = append(out, json.RawMessage(row))
		}
		respond(w, out)
	})
	s.Mux.HandleFunc("GET /api/v1/method01/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := s.record(w, "method01_live", r.PathValue("id"))
		if !ok {
			return
		}
		var value any
		if e := json.Unmarshal(raw, &value); e != nil {
			failure(w, 500, e)
			return
		}
		format := r.URL.Query().Get("format")
		if format == "" {
			format = "json"
		}
		media := map[string]string{"json": "application/json", "csv": "text/csv", "html": "text/html; charset=utf-8"}[format]
		if media == "" {
			failure(w, 400, fmt.Errorf("invalid export format"))
			return
		}
		w.Header().Set("Content-Type", media)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="method01-%s.%s"`, r.PathValue("id"), format))
		if e := method01.Export(w, format, value); e != nil {
			return
		}
	})
	s.Mux.HandleFunc("POST /api/v1/method01/analyze", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ FileID string }
		if !body(w, r, &input) {
			return
		}
		report, e := s.method01File(r.Context(), input.FileID)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, report)
	})
	s.Mux.HandleFunc("POST /api/v1/method01/compare", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ClientFileID, ServerFileID, ClientFlowID, ServerFlowID, Path string
			ClockOffsetMS                                                *float64
		}
		if !body(w, r, &in) {
			return
		}
		c, e := s.method01File(r.Context(), in.ClientFileID)
		if e != nil {
			failure(w, 400, e)
			return
		}
		v, e := s.method01File(r.Context(), in.ServerFileID)
		if e != nil {
			failure(w, 400, e)
			return
		}
		comparison, e := method01.Compare(c, v, in.ClientFlowID, in.ServerFlowID, in.Path, in.ClockOffsetMS)
		if e != nil {
			failure(w, 400, e)
			return
		}
		respond(w, comparison)
	})
	s.Mux.HandleFunc("POST /api/v1/method01/simulate", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Scenario, Payload                      string
			Sequence, Acknowledgment, Next, Window uint32
			IPv6                                   bool
		}
		if !body(w, r, &in) {
			return
		}
		sim, e := method01.Simulate(in.Scenario, in.Sequence, in.Acknowledgment, method01.Window{Next: in.Next, Size: in.Window, Evidence: "SIMULATED"}, []byte(in.Payload), in.IPv6)
		if e != nil {
			failure(w, 400, e)
			return
		}
		id := capture.ID()
		dir := filepath.Join(s.Root, "experiments", "method01", id)
		if e = os.MkdirAll(dir, 0700); e != nil {
			failure(w, 500, e)
			return
		}
		path := filepath.Join(dir, "simulation.pcap")
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			failure(w, 500, e)
			return
		}
		writer := pcapgo.NewWriter(f)
		e = writer.WriteFileHeader(65535, layers.LinkTypeRaw)
		for i, frame := range sim.Frames {
			if e != nil {
				break
			}
			e = writer.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(0, int64(i)*1000000), CaptureLength: len(frame), Length: len(frame)}, frame)
		}
		ce := f.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			failure(w, 500, e)
			return
		}
		info, e := os.Stat(path)
		if e != nil {
			failure(w, 500, e)
			return
		}
		file := capture.File{ID: id, Path: path, Name: "simulation.pcap", Kind: "SIMULATED", Created: time.Now().UTC(), Size: info.Size()}
		s.Capture.Register(file)
		if e = s.Store.Put("capture", id, file); e != nil {
			failure(w, 500, e)
			return
		}
		result := map[string]any{"ID": id, "CaptureID": id, "Simulation": sim}
		if e = s.Store.Put("method01_simulation", id, result); e != nil {
			failure(w, 500, e)
			return
		}
		respond(w, result)
	})
}
