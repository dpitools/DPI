package server

import (
	"fmt"
	"medodpi/internal/capture"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) exportPackets(w http.ResponseWriter, r *http.Request) {
	ids := map[uint64]bool{}
	text := r.URL.Query().Get("ids")
	if len(text) > 20000 {
		failure(w, 400, fmt.Errorf("selection exceeds URL bound"))
		return
	}
	if text != "" {
		for _, part := range strings.Split(text, ",") {
			id, e := strconv.ParseUint(part, 10, 64)
			if e != nil {
				failure(w, 400, fmt.Errorf("invalid packet selection"))
				return
			}
			ids[id] = true
		}
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "pcapng"
	}
	if format != "pcap" && format != "pcapng" {
		failure(w, 400, fmt.Errorf("unsupported export format"))
		return
	}
	rows, e := s.engine(r).Snapshot(r.URL.Query().Get("filter"), ids)
	if e != nil {
		failure(w, 400, e)
		return
	}
	if len(rows) == 0 {
		failure(w, 400, fmt.Errorf("no matching retained packets to export"))
		return
	}
	if format == "pcap" {
		for _, p := range rows {
			if p.LinkType != rows[0].LinkType {
				failure(w, 400, fmt.Errorf("mixed link types require PCAPNG"))
				return
			}
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=medodpi-selection."+format)
	if e = capture.Export(w, rows, format); e != nil {
		return
	}
}
