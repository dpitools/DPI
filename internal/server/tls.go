package server

import (
	"encoding/hex"
	"fmt"
	"io"
	"medodpi/internal/capture"
	"medodpi/internal/packet"
	"medodpi/internal/platform"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) tlsRoutes() {
	s.Mux.HandleFunc("GET /api/v1/flows/{id}/tls", func(w http.ResponseWriter, r *http.Request) {
		streams := s.engine(r).Stream(r.PathValue("id"), "first")
		if streams == nil {
			failure(w, 404, fmt.Errorf("flow not retained"))
			return
		}
		out := []any{}
		for _, stream := range streams {
			fields := []packet.Field{}
			warnings := []string{}
			if stream.Gaps > 0 || stream.Truncated {
				warnings = append(warnings, "Capture gaps or retention limits prevent complete TLS reconstruction")
			} else {
				b, e := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
				if e == nil {
					fields, warnings = packet.TLSStream(b)
				}
			}
			out = append(out, map[string]any{"Direction": stream.Direction, "Fields": fields, "Warnings": warnings, "Evidence": "Logical reconstructed-stream fields; overlaps use first-arrival policy; no invented packet byte offsets"})
		}
		respond(w, out)
	})
	s.Mux.HandleFunc("POST /api/v1/tls/keylog/remove", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Medo-Confirm") != "true" {
			failure(w, 400, fmt.Errorf("explicit removal confirmation required"))
			return
		}
		s.keylogMu.Lock()
		defer s.keylogMu.Unlock()
		path := s.keylog.Load().(string)
		tomb := path + ".deleting"
		renamed := false
		if path != "" {
			if e := os.Rename(path, tomb); e == nil {
				renamed = true
			} else if !os.IsNotExist(e) {
				failure(w, 500, fmt.Errorf("protected key log could not be removed"))
				return
			}
		}
		if _, e := s.Store.DB.Exec("DELETE FROM settings WHERE key='tls_keylog'"); e != nil {
			if renamed {
				_ = os.Rename(tomb, path)
			}
			failure(w, 500, fmt.Errorf("key-log settings could not be updated"))
			return
		}
		s.keylog.Store("")
		if renamed {
			if e := os.Remove(tomb); e != nil {
				respond(w, map[string]any{"Configured": false, "Warning": "Key log disabled; protected old file could not be deleted"})
				return
			}
		}
		respond(w, map[string]bool{"Configured": false})
	})
	s.Mux.HandleFunc("GET /api/v1/tls/keylog/status", func(w http.ResponseWriter, r *http.Request) {
		enabled := s.keylog.Load().(string) != ""
		respond(w, map[string]any{"Configured": enabled, "Evidence": "User-provided key log, protected local copy, optional TShark only; no arbitrary TLS decryption"})
	})
	s.Mux.HandleFunc("POST /api/v1/tls/keylog", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Medo-Confirm") != "true" {
			failure(w, 400, fmt.Errorf("explicit key-log import confirmation required"))
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if e != nil {
			failure(w, 400, fmt.Errorf("key log exceeds 2 MiB"))
			return
		}
		count := 0
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) != 3 {
				failure(w, 400, fmt.Errorf("invalid NSS key-log line (secret content not logged)"))
				return
			}
			random, e := hex.DecodeString(fields[1])
			secret, e2 := hex.DecodeString(fields[2])
			if e != nil || e2 != nil || len(random) != 32 || len(secret) < 16 || len(secret) > 128 {
				failure(w, 400, fmt.Errorf("invalid key-log field lengths"))
				return
			}
			count++
		}
		if count == 0 {
			failure(w, 400, fmt.Errorf("no key-log entries found"))
			return
		}
		s.keylogMu.Lock()
		defer s.keylogMu.Unlock()
		dir := filepath.Join(s.Root, "secrets", "tls")
		if e = os.MkdirAll(dir, 0700); e != nil {
			failure(w, 500, e)
			return
		}
		if e = platform.SecurePath(dir); e != nil {
			failure(w, 500, fmt.Errorf("secure storage unavailable"))
			return
		}
		id := capture.ID()
		path := filepath.Join(dir, id+".keys")
		if e = os.WriteFile(path, b, 0600); e != nil {
			failure(w, 500, fmt.Errorf("could not store key log"))
			return
		}
		if e = platform.SecurePath(path); e != nil {
			os.Remove(path)
			failure(w, 500, fmt.Errorf("secure key-log file permissions unavailable"))
			return
		}
		old := s.keylog.Load().(string)
		if old != "" {
			if e = os.Rename(old, old+".deleting"); e != nil && !os.IsNotExist(e) {
				os.Remove(path)
				failure(w, 500, fmt.Errorf("previous protected key log could not be replaced"))
				return
			}
		}
		if e = s.Store.SaveSettings(map[string]string{"tls_keylog": id}); e != nil {
			os.Remove(path)
			if old != "" {
				_ = os.Rename(old+".deleting", old)
			}
			failure(w, 500, e)
			return
		}
		s.keylog.Store(path)
		if old != "" {
			if e = os.Remove(old + ".deleting"); e != nil && !os.IsNotExist(e) {
				respond(w, map[string]any{"Configured": true, "Entries": count, "Warning": "New key log enabled; protected old file could not be deleted"})
				return
			}
		}
		respond(w, map[string]any{"Configured": true, "Entries": count})
	})
}
