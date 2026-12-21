package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"medodpi/internal/experiment"
	"medodpi/internal/platform"
	"medodpi/internal/vpn"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// This inventory never connects a provider, changes a host route or starts an
// unfiltered capture. Unavailable-control cases use a nonexistent managed ID.
type inventoryRoute struct {
	method, path, body string
	status             []int
	public, stream     bool
}

func inventoryRequest(t *testing.T, s *Server, method, path string, body []byte, authenticated bool, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8787/api/v1"+path, bytes.NewReader(body))
	if authenticated {
		r.Header.Set("X-Medo-Token", s.Token)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	if strings.HasPrefix(path, "/events/") && authenticated {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Millisecond)
		defer cancel()
		r = r.WithContext(ctx)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func inventoryServer(t *testing.T) (*Server, []byte, string, string, string, string) {
	t.Helper()
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	frames, e := experiment.Baseline(experiment.Config{})
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.Root, "inventory.pcap")
	if e = experiment.WriteCapture(path, frames); e != nil {
		t.Fatal(e)
	}
	if e = s.Capture.Import(path, "inventory.pcap"); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	old, e := s.Experiments.Run(experiment.Config{Method: 3, Trials: 1, Profile: "permissive"})
	if e != nil {
		t.Fatal(e)
	}
	advanced, e := s.Experiments.Run(experiment.Config{Method: 24, Trials: 1, Execution: "offline"})
	if e != nil {
		t.Fatal(e)
	}
	comparison := inventoryRequest(t, s, "POST", "/parsers/compare", []byte(`{"Protocol":"HTTP","Input":"GET / HTTP/1.1\r\nHost: example.test\r\n\r\n","Profiles":["strict","reference"]}`), true, nil)
	if comparison.Code != 200 {
		t.Fatalf("comparison setup: %d %s", comparison.Code, comparison.Body.String())
	}
	var saved struct{ ID string }
	if e = json.Unmarshal(comparison.Body.Bytes(), &saved); e != nil || saved.ID == "" {
		t.Fatal("comparison ID missing", e)
	}
	if e = s.Store.Put("vpn_session", "inventory-session", vpn.Session{ID: "inventory-session", State: "EXITED"}); e != nil {
		t.Fatal(e)
	}
	return s, b, s.Capture.Flows()[0].ID, old.ID, advanced.ID, saved.ID
}

func inventoryHasStatus(got int, allowed []int) bool {
	for _, code := range allowed {
		if got == code {
			return true
		}
	}
	return false
}

func TestRegisteredAPIRouteInventoryAndAuthentication(t *testing.T) {
	s, pcap, flow, old, advanced, comparison := inventoryServer(t)
	file := s.Capture.Status().FileID
	get := func(path string, codes ...int) inventoryRoute {
		if len(codes) == 0 {
			codes = []int{200}
		}
		return inventoryRoute{method: "GET", path: path, status: codes}
	}
	post := func(path, body string, codes ...int) inventoryRoute {
		return inventoryRoute{method: "POST", path: path, body: body, status: codes}
	}
	routes := []inventoryRoute{
		{method: "GET", path: "/session", status: []int{200}, public: true},
		{method: "GET", path: "/health", status: []int{200}, public: true},
		get("/system/info"), get("/system/capabilities"), get("/system/interfaces", 200, 503),
		get("/capture/status"), get("/capture/stats"),
		post("/capture/start", `{"Interface":"medodpi-interface-does-not-exist"}`, 400, 503),
		post("/capture/stop", "", 200), post("/capture/pause", "", 200), post("/capture/resume", "", 200),
		get("/packets?limit=2&offset=1&order=desc"), get("/packets/export?format=pcap&ids=1,2"),
		get("/packets/1"), get("/packets/1/bytes"), get("/packets/1/details"),
		get("/flows"), get("/flows/" + flow), get("/flows/" + flow + "/tcp-state"),
		get("/flows/" + flow + "/packets"), get("/flows/" + flow + "/stream?policy=last"), get("/flows/" + flow + "/tls"),
		get("/files"), post("/files/save", "", 200), get("/files/" + file),
		get("/methods"), get("/methods/1"), get("/methods/42"), get("/negative-tests"), get("/emulator/profiles"),
		get("/experiments"), get("/experiments/" + old), get("/experiments/" + old + "/files/experiment.pcap"),
		post("/experiments/plan", `{"Method":24}`, 200),
		post("/experiments/run", `{"Method":25,"Execution":"offline","Trials":1}`, 200),
		post("/experiments/cancel", "", 200),
		get("/laboratory/status"), get("/laboratory/verify"), post("/laboratory/verify", "", 200),
		post("/laboratory/setup", "", 501), post("/laboratory/cleanup", "", 501),
		get("/settings"), post("/settings", `{"theme":"light","refresh":"750","reassembly":"first"}`, 200),
		get("/reports/export?format=json"), get("/reports/export?format=csv"),
		get("/vpn/providers"), get("/vpn/instances"), get("/vpn/interfaces"), get("/vpn/routes", 200, 503),
		get("/vpn/status"), get("/vpn/proxies"), get("/vpn/statistics"), get("/vpn/profiles"),
		get("/vpn/route-lookup?target=1.1.1.1", 200, 501, 503), get("/vpn/route-lookup?target=example.test", 400),
		post("/vpn/profiles/import", `{"Provider":"xray","Name":"Inventory profile","Content":"{\"inbounds\":[{\"listen\":\"127.0.0.1\"}]}","Confirmed":false}`, 400),
		post("/vpn/profiles/remove", `{"ProfileID":"not-managed","Confirmed":true}`, 400),
		post("/vpn/connect", `{"ProfileID":"not-managed","Confirmed":true}`, 400),
		post("/vpn/disconnect", `{"InstanceID":"not-managed","Confirmed":true}`, 400),
		post("/vpn/reconnect", `{"InstanceID":"not-managed","Confirmed":true}`, 501),
		get("/vpn/sessions"), get("/vpn/sessions/inventory-session"), get("/vpn/traffic-paths", 200, 503), get("/vpn/health"),
		get("/vpn/capture/status"),
		get("/vpn/transport/status"),
		post("/vpn/transport/start", `{"Method":3,"Variant":2,"Target":"8.8.8.8","Port":443,"DurationSeconds":30,"Confirmed":true}`, 400),
		post("/vpn/transport/start", `{"Method":3,"Variant":0,"Target":"127.0.0.1","Port":443,"DurationSeconds":30,"Confirmed":true}`, 400),
		post("/vpn/transport/stop", `{"Confirmed":false}`, 400),
		post("/vpn/transport/stop", `{"Confirmed":true}`, 200),
		post("/vpn/capture/start", `{"InnerInterface":"same","OuterInterface":"same","Confirmed":true}`, 400),
		post("/vpn/capture/stop", `{"Confirmed":true}`, 200),
		get("/tls/keylog/status"), post("/tls/keylog", "", 400), post("/tls/keylog/remove", "", 400),
		get("/research/catalogue"), get("/research/catalogue/24"), get("/research/categories"), get("/research/scenarios/tcp-ip-composite"),
		get("/research/evidence"), get("/research/dependencies"), get("/research/quic/capability"), get("/research/quic/connections"),
		get("/parsers"), get("/parsers/HTTP.strict"),
		post("/parsers/compare", `{"Protocol":"HTTP","Input":"GET / HTTP/1.1\r\nHost: example.test\r\n\r\n","Profiles":["strict","reference"]}`, 200),
		get("/parsers/comparisons"), get("/parsers/comparisons/" + comparison), get("/parsers/comparisons/" + comparison + "/input"),
		get("/experiments/compatibility?method=24&mode=offline"),
		post("/experiments/validate", `{"Method":24,"Trials":1,"Execution":"offline"}`, 200),
		get("/experiments/status"), get("/experiments/runs"), get("/experiments/runs/" + advanced),
		get("/experiments/runs/" + advanced + "/artifacts"), get("/experiments/runs/" + advanced + "/artifacts/input.bin"),
		get("/flows/" + flow + "/protocol-analysis?protocol=HTTP"), get("/packets/4/protocol-analysis?protocol=HTTP"),
	}
	if platform.Find("tshark") == "" {
		routes = append(routes, get("/packets/1/dissection", 501))
	} else {
		routes = append(routes, get("/packets/1/dissection"), get("/packets?backend=tshark&filter=tcp"))
	}
	for _, kind := range []string{"protocols", "conversations", "endpoints", "tcp", "dns", "tls", "traffic"} {
		routes = append(routes, get("/statistics/"+kind))
	}
	for _, kind := range []string{"packets", "capture", "flows", "experiments", "vpn"} {
		r := get("/events/" + kind)
		r.stream = true
		routes = append(routes, r)
	}
	// Upload bytes are tested separately from JSON bodies.
	routes = append(routes, post("/files/open?name=inventory-upload.pcap", string(pcap), 200))
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			if !route.public {
				anon := inventoryRequest(t, s, route.method, route.path, []byte(route.body), false, nil)
				if anon.Code != 401 {
					t.Fatalf("anonymous access: %d %s", anon.Code, anon.Body.String())
				}
			}
			response := inventoryRequest(t, s, route.method, route.path, []byte(route.body), true, nil)
			if !inventoryHasStatus(response.Code, route.status) {
				t.Fatalf("status %d, expected %v: %s", response.Code, route.status, response.Body.String())
			}
			if route.stream {
				if response.Header().Get("Content-Type") != "text/event-stream" || !strings.Contains(response.Body.String(), "event: update") {
					t.Fatal("initial SSE event missing")
				}
			} else if response.Code >= 400 {
				var value struct {
					Error struct{ Code, Message string }
				}
				if e := json.Unmarshal(response.Body.Bytes(), &value); e != nil || value.Error.Message == "" {
					t.Fatalf("missing structured error: %s", response.Body.String())
				}
			}
		})
	}
}

func TestAPIInvalidInputsAndMethodDispatch(t *testing.T) {
	s, _, flow, _, _, _ := inventoryServer(t)
	cases := []inventoryRoute{
		{method: "GET", path: "/packets?channel=typo", status: []int{400}},
		{method: "GET", path: "/packets?backend=typo", status: []int{400}},
		{method: "GET", path: "/packets?limit=-1", status: []int{400}},
		{method: "GET", path: "/packets?offset=abc", status: []int{400}},
		{method: "GET", path: "/packets?after=nan", status: []int{400}},
		{method: "GET", path: "/packets?order=typo", status: []int{400}},
		{method: "GET", path: "/packets?filter=invalid_field", status: []int{400}},
		{method: "GET", path: "/packets/not-a-number", status: []int{400}},
		{method: "GET", path: "/packets/999999", status: []int{404}},
		{method: "GET", path: "/packets/export?format=zip", status: []int{400}},
		{method: "GET", path: "/packets/export?ids=1,999999", status: []int{400}},
		{method: "GET", path: "/flows/missing", status: []int{404}},
		{method: "GET", path: "/flows/" + flow + "/stream?policy=typo", status: []int{400}},
		{method: "GET", path: "/files/missing", status: []int{404}},
		{method: "POST", path: "/files/open?name=bad.txt", body: "not a capture", status: []int{400}},
		{method: "POST", path: "/settings", body: `{"theme":"purple"}`, status: []int{400}},
		{method: "POST", path: "/settings", body: `{"theme":"light"}{}`, status: []int{400}},
		{method: "POST", path: "/settings", body: `{"unknown":"x"}`, status: []int{400}},
		{method: "POST", path: "/capture/start", body: `{"Unknown":1}`, status: []int{400}},
		{method: "GET", path: "/methods/58", status: []int{404}},
		{method: "GET", path: "/experiments/missing", status: []int{404}},
		{method: "POST", path: "/experiments/plan", body: `{"Method":0}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":42,"Trials":1,"Execution":"offline"}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":24,"Trials":0}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":24,"Trials":1,"ParserProfiles":["invalid"]}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":24,"Trials":1,"Input":"a","InputBase64":"Yg=="}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":35,"Trials":1,"Input":"not the controlled fixture"}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":37,"Trials":1,"Execution":"local-endpoint","Confirmed":true,"Input":"unrelated to generated TLS handshake"}`, status: []int{400}},
		{method: "POST", path: "/experiments/run", body: `{"Method":37,"Trials":1,"Execution":"local-endpoint","Confirmed":true,"Hostname":"unrelated.test"}`, status: []int{400}},
		{method: "GET", path: "/reports/export?format=zip", status: []int{400}},
		{method: "GET", path: "/research/catalogue/0", status: []int{404}},
		{method: "GET", path: "/parsers/missing", status: []int{404}},
		{method: "GET", path: "/parsers/comparisons/missing", status: []int{404}},
		{method: "POST", path: "/parsers/compare", body: `{"Protocol":"SMTP","Input":"x"}`, status: []int{400}},
		{method: "POST", path: "/parsers/compare", body: `{"Protocol":"HTTP","Profiles":["DNS.strict"]}`, status: []int{400}},
		{method: "POST", path: "/parsers/compare", body: `{"Protocol":"HTTP","InputBase64":"!"}`, status: []int{400}},
		{method: "GET", path: "/experiments/compatibility", status: []int{400}},
		{method: "POST", path: "/experiments/validate", body: `{"Method":24,"Unexpected":1}`, status: []int{400}},
		{method: "GET", path: "/experiments/runs/missing", status: []int{404}},
		{method: "GET", path: "/vpn/sessions/missing", status: []int{404}},
		{method: "GET", path: "/not-a-route", status: []int{404}},
		{method: "POST", path: "/not-a-route", status: []int{404}},
		{method: "DELETE", path: "/methods", status: []int{405}},
		{method: "POST", path: "/research/catalogue", body: `{}`, status: []int{405}},
		{method: "GET", path: "/parsers/compare", status: []int{405}},
		{method: "DELETE", path: "/experiments/runs", status: []int{405}},
		{method: "POST", path: "/events/packets", status: []int{405}},
	}
	for _, c := range cases {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			r := inventoryRequest(t, s, c.method, c.path, []byte(c.body), true, nil)
			if !inventoryHasStatus(r.Code, c.status) {
				t.Fatalf("status %d expected %v: %s", r.Code, c.status, r.Body.String())
			}
			if r.Code == 405 && r.Header().Get("Allow") == "" {
				t.Fatal("method rejection must identify allowed methods")
			}
		})
	}
}

func TestAPIComparisonHistoryHasConsistentIdentityAndOriginalInput(t *testing.T) {
	s, _, _, _, advanced, _ := inventoryServer(t)
	response := inventoryRequest(t, s, "GET", "/parsers/comparisons", nil, true, nil)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	var rows []struct {
		ID       string
		Artifact struct{ SHA256 string }
	}
	if e := json.Unmarshal(response.Body.Bytes(), &rows); e != nil || len(rows) < 2 {
		t.Fatal("comparison history missing", e)
	}
	foundAdvanced := false
	for _, row := range rows {
		if row.ID == "" || row.Artifact.SHA256 == "" {
			t.Fatalf("comparison lacks stable identity/artifact: %+v", row)
		}
		if row.ID == advanced {
			foundAdvanced = true
		}
		input := inventoryRequest(t, s, "GET", "/parsers/comparisons/"+row.ID+"/input", nil, true, nil)
		if input.Code != 200 || input.Body.Len() == 0 {
			t.Fatalf("listed original comparison input unavailable: %s -> %d %s", row.ID, input.Code, input.Body.String())
		}
		hash := sha256.Sum256(input.Body.Bytes())
		if hex.EncodeToString(hash[:]) != row.Artifact.SHA256 {
			t.Fatalf("comparison artifact differs from preserved original input: %s", row.ID)
		}
	}
	if !foundAdvanced {
		t.Fatal("advanced comparison absent from history")
	}
}

func TestAPIFailedExperimentStorageDoesNotOrphanArtifacts(t *testing.T) {
	for _, method := range []int{3, 24} {
		t.Run(fmt.Sprintf("method%02d", method), func(t *testing.T) {
			s, e := New(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if _, e = s.Store.DB.Exec(`CREATE TRIGGER audit_fail_experiment BEFORE INSERT ON records WHEN NEW.kind='experiment' BEGIN SELECT RAISE(ABORT,'injected audit storage failure'); END`); e != nil {
				t.Fatal(e)
			}
			body := fmt.Sprintf(`{"Method":%d,"Trials":1}`, method)
			r := inventoryRequest(t, s, "POST", "/experiments/run", []byte(body), true, nil)
			if r.Code < 400 {
				t.Fatal("storage failure reported success")
			}
			dir := filepath.Join(s.Root, "experiments", fmt.Sprintf("method%02d", method))
			entries, e := os.ReadDir(dir)
			if e != nil && !os.IsNotExist(e) {
				t.Fatal(e)
			}
			if len(entries) != 0 {
				t.Fatalf("failed unrecorded experiment left %d artifact directories", len(entries))
			}
			rows, e := s.Store.List("experiment")
			if e != nil || len(rows) != 0 {
				t.Fatal("partial experiment record survived failure", e)
			}
		})
	}
}

func TestAPIProtectedLocalProfileAndKeyLogLifecycle(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	profile := inventoryRequest(t, s, "POST", "/vpn/profiles/import", []byte(`{"Provider":"xray","Name":"Inventory local metadata only","Content":"{\"inbounds\":[{\"listen\":\"127.0.0.1\"}]}","Confirmed":true}`), true, nil)
	if profile.Code != 200 {
		t.Fatalf("local protected profile import: %d %s", profile.Code, profile.Body.String())
	}
	var imported vpn.Profile
	if e = json.Unmarshal(profile.Body.Bytes(), &imported); e != nil || imported.ID == "" || imported.File != "" {
		t.Fatal("profile response identity/redaction", e)
	}
	for _, confirmed := range []bool{false, true} {
		request := fmt.Sprintf(`{"ProfileID":%q,"Confirmed":%t}`, imported.ID, confirmed)
		removed := inventoryRequest(t, s, "POST", "/vpn/profiles/remove", []byte(request), true, nil)
		want := 400
		if confirmed {
			want = 200
		}
		if removed.Code != want {
			t.Fatalf("remove confirmation boundary: %d %s", removed.Code, removed.Body.String())
		}
	}
	var remaining int
	if e = s.Store.DB.QueryRow("SELECT count(*) FROM vpn_profiles WHERE id=?", imported.ID).Scan(&remaining); e != nil || remaining != 0 {
		t.Fatal("profile mirror survived removal", e)
	}
	// Synthetic zeros are not a key from any user connection. Nothing decrypts or
	// transmits data during this storage-only workflow.
	keylog := "CLIENT_RANDOM " + strings.Repeat("0", 64) + " " + strings.Repeat("1", 96) + "\n"
	added := inventoryRequest(t, s, "POST", "/tls/keylog", []byte(keylog), true, map[string]string{"X-Medo-Confirm": "true"})
	if added.Code != 200 {
		t.Fatalf("protected synthetic key-log import: %d %s", added.Code, added.Body.String())
	}
	path := s.keylog.Load().(string)
	if _, e = os.Stat(path); e != nil {
		t.Fatal("key-log reference has no protected file", e)
	}
	settings := inventoryRequest(t, s, "GET", "/settings", nil, true, nil)
	if strings.Contains(settings.Body.String(), "tls_keylog") || strings.Contains(settings.Body.String(), strings.Repeat("1", 32)) {
		t.Fatal("sensitive key-log reference/content exposed through settings")
	}
	remove := inventoryRequest(t, s, "POST", "/tls/keylog/remove", nil, true, map[string]string{"X-Medo-Confirm": "true"})
	if remove.Code != 200 || s.keylog.Load().(string) != "" {
		t.Fatalf("key-log remove failed: %d %s", remove.Code, remove.Body.String())
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("removed key-log file survived", e)
	}
}

func TestAPIFailedUploadKeepsLoadedCaptureAndRemovesRejectedFile(t *testing.T) {
	s, _, _, _, _, _ := inventoryServer(t)
	before := s.Capture.Status()
	r := inventoryRequest(t, s, "POST", "/files/open?name=malformed.pcap", []byte("invalid packet capture"), true, nil)
	if r.Code != 400 {
		t.Fatalf("malformed import accepted: %d %s", r.Code, r.Body.String())
	}
	after := s.Capture.Status()
	if before.FileID != after.FileID || before.Packets != after.Packets || s.Capture.Packet(1) == nil {
		t.Fatal("failed upload replaced the existing session")
	}
	entries, e := os.ReadDir(filepath.Join(s.Root, "captures", "imported"))
	if e != nil && !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if len(entries) != 0 {
		t.Fatal("rejected upload left an orphaned capture")
	}
}

func TestConcurrentTLSKeyLogReplacementAndRemovalStayConsistent(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	client := server.Client()
	const keylog = "CLIENT_RANDOM " + "0000000000000000000000000000000000000000000000000000000000000000 " + "111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111" + "\n"
	var wg sync.WaitGroup
	errors := make(chan error, 16)
	for i := 0; i < 8; i++ {
		for _, operation := range []struct {
			path string
			body string
		}{
			{"/api/v1/tls/keylog", keylog},
			{"/api/v1/tls/keylog/remove", ""},
		} {
			wg.Add(1)
			go func(operation struct{ path, body string }) {
				defer wg.Done()
				req, requestErr := http.NewRequest(http.MethodPost, server.URL+operation.path, strings.NewReader(operation.body))
				if requestErr != nil {
					errors <- requestErr
					return
				}
				req.Header.Set("X-Medo-Token", s.Token)
				req.Header.Set("X-Medo-Confirm", "true")
				resp, requestErr := client.Do(req)
				if requestErr != nil {
					errors <- requestErr
					return
				}
				_, readErr := io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if readErr != nil {
					errors <- readErr
				} else if resp.StatusCode != http.StatusOK {
					errors <- fmt.Errorf("%s returned %d", operation.path, resp.StatusCode)
				}
			}(operation)
		}
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	settings := s.Store.Settings()
	activePath := s.keylog.Load().(string)
	if activePath == "" {
		if _, exists := settings["tls_keylog"]; exists {
			t.Fatal("database retained a key-log pointer after removal")
		}
	} else {
		if settings["tls_keylog"] != strings.TrimSuffix(filepath.Base(activePath), ".keys") {
			t.Fatal("database and in-memory key-log pointers diverged")
		}
		if _, err = os.Stat(activePath); err != nil {
			t.Fatalf("active key-log file is missing: %v", err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "secrets", "tls"))
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	if activePath != "" {
		want = 1
	}
	if len(entries) != want {
		t.Fatalf("found %d protected key-log artifacts, expected %d", len(entries), want)
	}
}
