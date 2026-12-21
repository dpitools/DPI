package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"medodpi/internal/experiment"
	"net/http/httptest"
	"testing"
)

func requestAPI(s *Server, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, bytes.NewBufferString(body))
	r.Header.Set("X-Medo-Token", s.Token)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func TestExpandedResearchAPIsPreserveResultsAndArtifacts(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	w := requestAPI(s, "GET", "/api/v1/research/catalogue", "")
	var methods []experiment.Method
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &methods) != nil || len(methods) != experiment.MethodCount {
		t.Fatalf("catalogue: %d %s", w.Code, w.Body.String())
	}
	for _, path := range []string{"/research/catalogue/42", "/research/categories", "/research/evidence", "/research/dependencies", "/parsers", "/parsers/HTTP.strict", "/experiments/status", "/experiments/runs"} {
		w = requestAPI(s, "GET", "/api/v1"+path, "")
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	w = requestAPI(s, "GET", "/api/v1/experiments/capabilities", "")
	var capabilities []experiment.MethodCapability
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &capabilities) != nil || len(capabilities) != experiment.MethodCount {
		t.Fatalf("capabilities: %d %s", w.Code, w.Body.String())
	}
	w = requestAPI(s, "GET", "/api/v1/experiments/compatibility?method=42&mode=lab", "")
	var check experiment.Compatibility
	if json.Unmarshal(w.Body.Bytes(), &check) != nil || check.Available || len(check.Missing) == 0 {
		t.Fatal("migration did not fail closed")
	}
	w = requestAPI(s, "POST", "/api/v1/experiments/run", `{"Method":24,"Execution":"offline","Trials":1}`)
	var result experiment.Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Artifacts) < 5 {
		t.Fatalf("run: %d %s", w.Code, w.Body.String())
	}
	for _, path := range []string{"/experiments/" + result.ID, "/experiments/runs/" + result.ID, "/experiments/runs/" + result.ID + "/artifacts", "/experiments/runs/" + result.ID + "/artifacts/input.bin", "/experiments/" + result.ID + "/files/experiment.pcap"} {
		w = requestAPI(s, "GET", "/api/v1"+path, "")
		if w.Code != 200 {
			t.Fatalf("saved result %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	for _, body := range []string{`{"Method":42,"Execution":"lab","Trials":1}`, `{"Method":24,"ParserProfiles":["invented"]}`, `{"Method":37,"Execution":"local-endpoint","Trials":1}`, `{"Method":24,"Trials":0}`} {
		w = requestAPI(s, "POST", "/api/v1/experiments/run", body)
		if w.Code != 400 {
			t.Fatalf("invalid run accepted %s: %d", body, w.Code)
		}
	}
	w = requestAPI(s, "POST", "/api/v1/experiments/validate", `{"Method":37,"Execution":"offline","Trials":1}`)
	if w.Code != 200 {
		t.Fatalf("validate: %s", w.Body.String())
	}
}
func TestParserComparisonPreservesInputAndRejectsBadProfiles(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	input := "GET http://uri.test/research HTTP/1.1\r\nHost: header.test\r\n\r\n"
	payload, _ := json.Marshal(map[string]any{"Protocol": "HTTP", "Input": input, "Profiles": []string{"HTTP.strict", "HTTP.reference", "HTTP.experimental-cl"}})
	w := requestAPI(s, "POST", "/api/v1/parsers/compare", string(payload))
	var comparison parserComparison
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &comparison) != nil || comparison.ID == "" || len(comparison.Results) != 3 {
		t.Fatalf("comparison: %d %s", w.Code, w.Body.String())
	}
	w = requestAPI(s, "GET", "/api/v1/parsers/comparisons/"+comparison.ID+"/input", "")
	if w.Code != 200 || w.Body.String() != input {
		t.Fatal("original comparison input not preserved")
	}
	w = requestAPI(s, "POST", "/api/v1/parsers/compare", `{"Protocol":"HTTP","Input":"x","Profiles":["DNS.strict"]}`)
	if w.Code != 400 {
		t.Fatal("wrong protocol profile accepted")
	}
	w = requestAPI(s, "POST", "/api/v1/parsers/compare", `{"Protocol":"HTTP","Input":"x","Profiles":["unknown"]}`)
	if w.Code != 400 {
		t.Fatal("unknown profile accepted")
	}
	w = requestAPI(s, "POST", "/api/v1/parsers/compare", `{"Protocol":"HTTP","Input":"x"} {"Protocol":"DNS"}`)
	if w.Code != 400 {
		t.Fatal("trailing JSON accepted")
	}
}

func TestAll54StableIdentitiesAndAddedMethodsPersistThroughAPI(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id := 1; id <= experiment.MethodCount; id++ {
		key := fmt.Sprintf("method-%02d", id)
		w := requestAPI(s, "GET", "/api/v1/research/catalogue/"+key, "")
		var method experiment.Method
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &method) != nil || method.ID != id || method.StableID != key {
			t.Fatalf("stable identity %s: %d %s", key, w.Code, w.Body.String())
		}
	}
	for _, id := range []int{42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54} {
		mode, confirmed := "offline", false
		if id == 42 {
			mode, confirmed = "local-endpoint", true
		}
		config := fmt.Sprintf(`{"Method":%d,"Execution":%q,"Trials":1,"Confirmed":%t}`, id, mode, confirmed)
		w := requestAPI(s, "POST", "/api/v1/experiments/validate", config)
		if w.Code != 200 {
			t.Fatalf("validate %d: %s", id, w.Body.String())
		}
		w = requestAPI(s, "POST", "/api/v1/experiments/run", config)
		var result experiment.Result
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Method != id || len(result.Artifacts) == 0 {
			t.Fatalf("run %d: %d %s", id, w.Code, w.Body.String())
		}
		for _, artifact := range result.Artifacts {
			w = requestAPI(s, "GET", "/api/v1/experiments/runs/"+result.ID+"/artifacts/"+artifact.Name, "")
			if w.Code != 200 || int64(w.Body.Len()) != artifact.Bytes {
				t.Fatalf("artifact %s: %d", artifact.Name, w.Code)
			}
		}
	}
}
