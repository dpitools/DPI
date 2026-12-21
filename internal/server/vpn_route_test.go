package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVPNRouteLookupRejectsNonIPTarget(t *testing.T) {
	mux := http.NewServeMux()
	s := &Server{Mux: mux}
	s.vpnRoutes()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/vpn/route-lookup?target=example.test", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
