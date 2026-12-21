package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"medodpi/internal/experiment"
	"medodpi/internal/packet"
	"medodpi/internal/platform"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionSecurityAndRealCaptureImport(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	resp, e := c.Get(ts.URL + "/api/v1/packets")
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal("anonymous data request allowed")
	}
	resp, _ = c.Get(ts.URL + "/api/v1/session")
	var session map[string]string
	json.NewDecoder(resp.Body).Decode(&session)
	resp.Body.Close()
	token := session["Token"]
	if len(token) < 32 {
		t.Fatal("weak session token")
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/settings", bytes.NewBufferString(`{"theme":"light"}`))
	resp, _ = c.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatal("missing CSRF header accepted")
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/settings", bytes.NewBufferString(`{"theme":"light"}`))
	req.Header.Set("X-Medo-Token", token)
	req.Header.Set("Origin", "http://evil.example")
	resp, _ = c.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatal("cross origin accepted")
	}
	req, _ = http.NewRequest("GET", ts.URL+"/api/v1/health", nil)
	req.Host = "evil.example"
	resp, _ = c.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatal("host rebinding accepted")
	}
	frames, _ := experiment.Baseline(experiment.Config{})
	path := filepath.Join(t.TempDir(), "fixture.pcap")
	experiment.WriteCapture(path, frames)
	b, _ := os.ReadFile(path)
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/files/open?name=test.pcap", bytes.NewReader(b))
	req.Header.Set("X-Medo-Token", token)
	resp, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatal(string(b))
	}
	resp.Body.Close()
	resp, _ = c.Get(ts.URL + "/api/v1/packets/1")
	var detail map[string]any
	json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()
	if detail["Hex"] == "" || detail["Fields"] == nil {
		t.Fatal("packet byte/tree details missing")
	}
	resp, _ = c.Get(ts.URL + "/api/v1/flows")
	var flows []any
	json.NewDecoder(resp.Body).Decode(&flows)
	resp.Body.Close()
	if len(flows) != 1 {
		t.Fatal("flow API not backed by decoder")
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/experiments/run", bytes.NewBufferString(`{"Method":3,"Profile":"permissive","Trials":2,"Execution":"simulation"}`))
	req.Header.Set("X-Medo-Token", token)
	resp, _ = c.Do(req)
	var result experiment.Result
	json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()
	if result.ID == "" {
		t.Fatal("experiment not saved")
	}
	resp, _ = c.Get(fmt.Sprintf("%s/api/v1/experiments/%s/files/experiment.pcap", ts.URL, result.ID))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("fixture download unavailable")
	}
}
func TestSSEHasBatchAndHeartbeatInfrastructure(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/v1/events/capture", nil)
	req.Header.Set("X-Medo-Token", s.Token)
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	if r.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal("SSE header")
	}
	b := make([]byte, 1024)
	n, e := r.Body.Read(b)
	if e != nil || n == 0 {
		t.Fatal("SSE retry / reconnection preamble missing")
	}
}

func TestPacketSSERequalifiesCursorAfterCaptureReplacement(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	frames, err := experiment.Baseline(experiment.Config{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.pcap")
	if err = experiment.WriteCapture(path, frames); err != nil {
		t.Fatal(err)
	}
	if err = s.Capture.Import(path, "fixture.pcap"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/events/packets", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Medo-Token", s.Token)
	req.Header.Set("Last-Event-ID", "old-capture:4")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	var eventID, data string
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatal(readErr)
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "id: ") {
			eventID = strings.TrimPrefix(line, "id: ")
		} else if strings.HasPrefix(line, "data: ") {
			data = strings.TrimPrefix(line, "data: ")
		} else if line == "" && data != "" {
			break
		}
	}
	var value struct {
		Packets []*packet.Packet
		Reset   bool
	}
	if err = json.Unmarshal([]byte(data), &value); err != nil {
		t.Fatal(err)
	}
	if !value.Reset || len(value.Packets) != len(frames) || !strings.HasPrefix(eventID, s.Capture.Status().FileID+":") {
		t.Fatalf("stale cursor was not reset to the new capture: id=%q reset=%v packets=%d", eventID, value.Reset, len(value.Packets))
	}
	cancel()
}

func TestOptionalTSharkAndExportEndpoints(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	frames, _ := experiment.Baseline(experiment.Config{})
	path := filepath.Join(s.Root, "test.pcap")
	experiment.WriteCapture(path, frames)
	if e = s.Capture.Import(path, "test.pcap"); e != nil {
		t.Fatal(e)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	for _, suffix := range []string{"/packets/export?format=pcapng&ids=1,2", "/packets/export?format=pcap&filter=tcp"} {
		req, _ := http.NewRequest("GET", ts.URL+"/api/v1"+suffix, nil)
		req.Header.Set("X-Medo-Token", s.Token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatal("export failed", suffix)
		}
	}
	if platform.Find("tshark") == "" {
		t.Skip("optional TShark is not installed")
	}
	for _, suffix := range []string{"/packets/1/dissection", "/packets?backend=tshark&filter=tcp.flags.syn%20%3D%3D%201"} {
		req, _ := http.NewRequest("GET", ts.URL+"/api/v1"+suffix, nil)
		req.Header.Set("X-Medo-Token", s.Token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("TShark failed: %s", b)
		}
	}
}
