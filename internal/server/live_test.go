package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"medodpi/internal/experiment"
)

func TestLivePreflightPersistsHonestBlockedReport(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, config := range []experiment.Config{
		{Method: 13, Execution: "live", Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "lo"},
		{Method: 24, Execution: "live", Trials: 1, Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "lo", LiveTarget: "192.0.2.1"},
		{Method: 24, Execution: "live", Trials: 1, Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "eth0"},
		{Method: 24, Execution: "live", Trials: 1},
		{Method: 48, Execution: "live", Trials: 1, Confirmed: true, NetworkMode: "CONTROLLED_LAB", LiveInterface: "lo"},
	} {
		result, err := s.runExperiment(context.Background(), config)
		if err != nil {
			t.Fatal(err)
		}
		if result.Live == nil || result.Outcome != "MISSING REQUIREMENTS" || result.Live.Outcome.Executed != "NOT_EXECUTED" || len(result.Live.Captures) > 0 || result.Live.CapturePackets != 0 {
			t.Fatalf("false preflight success: %+v", result)
		}
		raw, err := s.Store.Get("experiment", result.ID)
		if err != nil {
			t.Fatal(err)
		}
		var restored experiment.Result
		if json.Unmarshal(raw, &restored) != nil || restored.Live == nil || restored.Live.Status != "MISSING REQUIREMENTS" {
			t.Fatalf("blocked history lost: %s", raw)
		}
	}
}
func TestLiveRunRouteCannotBypassCapturePreflight(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	request := httptest.NewRequest("POST", "http://127.0.0.1/api/v1/experiments/run", bytes.NewBufferString(`{"Method":24,"Execution":"live","Trials":1,"Confirmed":true,"NetworkMode":"CONTROLLED_LAB","LiveInterface":"eth0"}`))
	request.Header.Set("X-Medo-Token", s.Token)
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "MISSING REQUIREMENTS") || !strings.Contains(response.Body.String(), "NOT_EXECUTED") {
		t.Fatalf("API bypasses live preflight: %d %s", response.Code, response.Body.String())
	}
}
func TestOwnedEndpointFilterRejectsWidening(t *testing.T) {
	filter, err := ownedEndpoint("127.0.0.1:23456", "tcp")
	if err != nil || filter != "tcp and host 127.0.0.1 and port 23456" {
		t.Fatal(filter, err)
	}
	for _, address := range []string{"localhost:80", "192.0.2.1:80", "0.0.0.0:80", "127.0.0.1:0", "127.0.0.1:70000", "127.0.0.1:80 or tcp", "[::1]:80"} {
		if _, err := ownedEndpoint(address, "tcp"); err == nil {
			t.Fatal("invalid capture scope", address)
		}
	}
	if _, err := ownedEndpoint("127.0.0.1:1234", "tcp or udp"); err == nil {
		t.Fatal("BPF transport injection accepted")
	}
}
func TestLiveSessionWithoutCandidateCannotComplete(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	session := &liveSession{server: s, report: &experiment.LiveExecution{}}
	if session.Report().Status == "COMPLETED" {
		t.Fatal("empty run completed")
	}
	if err := session.Begin(context.Background(), "127.0.0.1:12345", "tcp", true); err == nil {
		t.Fatal("candidate started without validated plan")
	}
}
