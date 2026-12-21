package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"medodpi/internal/packet"
	"medodpi/internal/platform"
	"net/http"
	"slices"
	"strconv"
	"time"
)

func (s *Server) acquireTShark(w http.ResponseWriter) bool {
	select {
	case s.tsharkSlots <- struct{}{}:
		return true
	default:
		failure(w, 429, fmt.Errorf("optional dissection is busy; retry after current requests finish"))
		return false
	}
}
func (s *Server) extendedDissection(w http.ResponseWriter, r *http.Request) {
	if !s.acquireTShark(w) {
		return
	}
	defer func() { <-s.tsharkSlots }()
	s.keylogMu.RLock()
	defer s.keylogMu.RUnlock()
	binary := platform.Find("tshark")
	if binary == "" {
		failure(w, 501, fmt.Errorf("TShark is optional and not installed; native protocol details remain available"))
		return
	}
	number, e := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if e != nil || number == 0 {
		failure(w, 400, fmt.Errorf("invalid packet number"))
		return
	}
	m := s.engine(r)
	status := m.Status()
	if status.State == "capturing" || status.State == "loading" {
		failure(w, 409, fmt.Errorf("stop or save the capture before optional TShark dissection"))
		return
	}
	f, ok := m.File(status.FileID)
	if !ok {
		failure(w, 404, fmt.Errorf("capture archive unavailable"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	args := []string{"-n", "-r", f.Path, "-Y", fmt.Sprintf("frame.number == %d", number), "-T", "json"}
	if key := s.keylog.Load().(string); key != "" {
		args = append(args, "-o", "tls.keylog_file:"+key)
	}
	cmd := platform.Command(ctx, binary, args...)
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		failure(w, 500, e)
		return
	}
	if e = cmd.Start(); e != nil {
		failure(w, 503, e)
		return
	}
	b, e := io.ReadAll(io.LimitReader(pipe, 8*1024*1024+1))
	if len(b) > 8*1024*1024 {
		cancel()
		cmd.Wait()
		failure(w, 413, fmt.Errorf("extended dissection exceeds response bound"))
		return
	}
	wait := cmd.Wait()
	if e != nil || wait != nil || !json.Valid(b) {
		failure(w, 400, fmt.Errorf("TShark could not dissect this packet; check archive validity and timeout"))
		return
	}
	if m.Status().FileID != status.FileID {
		failure(w, 409, fmt.Errorf("capture changed during dissection"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func (s *Server) tsharkPackets(w http.ResponseWriter, r *http.Request) {
	if !s.acquireTShark(w) {
		return
	}
	defer func() { <-s.tsharkSlots }()
	s.keylogMu.RLock()
	defer s.keylogMu.RUnlock()
	binary := platform.Find("tshark")
	if binary == "" {
		failure(w, 501, fmt.Errorf("optional TShark backend is not installed"))
		return
	}
	m := s.engine(r)
	st := m.Status()
	if st.State == "capturing" || st.State == "loading" {
		failure(w, 409, fmt.Errorf("stop capture before archive-based TShark filtering; native display filters work live"))
		return
	}
	file, ok := m.File(st.FileID)
	if !ok {
		failure(w, 404, fmt.Errorf("no capture archive"))
		return
	}
	expr := r.URL.Query().Get("filter")
	if len(expr) > 4096 {
		failure(w, 400, fmt.Errorf("filter is too long"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	args := []string{"-n", "-r", file.Path, "-T", "fields", "-e", "frame.number"}
	if expr != "" {
		args = append(args, "-Y", expr)
	}
	if key := s.keylog.Load().(string); key != "" {
		args = append(args, "-o", "tls.keylog_file:"+key)
	}
	cmd := platform.Command(ctx, binary, args...)
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		failure(w, 503, e)
		return
	}
	var stderr platform.LimitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Start(); e != nil {
		failure(w, 503, e)
		return
	}
	retained, _ := m.Snapshot("", nil)
	wanted := map[uint64]bool{}
	for _, p := range retained {
		wanted[p.Number] = true
	}
	selected := map[uint64]bool{}
	archived := 0
	scanner := bufio.NewScanner(pipe)
	for scanner.Scan() {
		id, e := strconv.ParseUint(scanner.Text(), 10, 64)
		if e == nil {
			archived++
			if wanted[id] {
				selected[id] = true
			}
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		cancel()
	}
	if e = cmd.Wait(); e != nil || scanErr != nil {
		failure(w, 400, fmt.Errorf("TShark filter failed: %s", stderr.String()))
		return
	}
	rows := make([]*packet.Packet, 0)
	for _, p := range retained {
		if selected[p.Number] {
			rows = append(rows, p)
		}
	}
	after, offset, limit, descending, e := pagination(r)
	if e != nil {
		failure(w, 400, e)
		return
	}
	if m.Status().FileID != st.FileID {
		failure(w, 409, fmt.Errorf("capture changed during filtering"))
		return
	}
	rows = slices.DeleteFunc(rows, func(p *packet.Packet) bool { return p.Number <= after })
	if descending {
		slices.Reverse(rows)
	}
	count := len(rows)
	offset = max(0, min(offset, count))
	rows = rows[offset:min(count, offset+limit)]
	respond(w, map[string]any{"Packets": rows, "Matching": count, "ArchivedMatching": archived, "Retained": st.Retained, "Coverage": "TShark evaluates the archived capture; table shows retained matching packets", "Backend": "TShark"})
}
