package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"medodpi/internal/experiment/method01"
)

func TestMethod01ClientAPIAndOfflineArtifacts(t *testing.T) {
	t.Setenv("MEDODPI_METHOD01_CONFIG", "")
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1/api/v1"+path, bytes.NewBufferString(body))
		r.Header.Set("X-Medo-Token", s.Token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	// A live request cannot silently become a simulated run or pick any IP.
	blocked := request("POST", "/method01/live", `{"TargetName":"not-configured","Profile":"B","Interface":"lo","Mode":"DIRECT","Payload":"controlled","Activated":true}`)
	if blocked.Code != 400 {
		t.Fatalf("disabled live request accepted: %s", blocked.Body.String())
	}
	sim := request("POST", "/method01/simulate", `{"Scenario":"C","Sequence":1001,"Acknowledgment":5001,"Next":1001,"Window":100,"Payload":"controlled","IPv6":true}`)
	if sim.Code != 200 {
		t.Fatal(sim.Code, sim.Body.String())
	}
	var result struct{ ID, CaptureID string }
	if e = json.Unmarshal(sim.Body.Bytes(), &result); e != nil || result.CaptureID == "" {
		t.Fatal(e, sim.Body.String())
	}
	raw := request("GET", "/files/"+result.CaptureID, "")
	if raw.Code != 200 || raw.Body.Len() < 40 {
		t.Fatal("synthetic PCAP export failed")
	}
	analyzed := request("POST", "/method01/analyze", `{"FileID":"`+result.CaptureID+`"}`)
	if analyzed.Code != 200 {
		t.Fatal(analyzed.Code, analyzed.Body.String())
	}
	var report method01.CaptureReport
	if e = json.Unmarshal(analyzed.Body.Bytes(), &report); e != nil || report.TCPPackets != 2 || report.Classes["INSUFFICIENT_STATE"] != 2 {
		t.Fatal(e, analyzed.Body.String())
	}
	// Persisted live reports export exactly their actual evidence categories.
	id := "0123456789abcdef01234567"
	if e = s.Store.Put("method01_live", id, method01.LiveReport{ID: id, Execution: "LIVE", Status: "INCONCLUSIVE", DPIConclusion: "UNVERIFIED"}); e != nil {
		t.Fatal(e)
	}
	for _, format := range []string{"json", "csv", "html"} {
		w := request("GET", "/method01/runs/"+id+"?format="+format, "")
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("UNVERIFIED")) {
			t.Fatal(format, w.Code, w.Body.String())
		}
	}
}
