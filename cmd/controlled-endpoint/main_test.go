package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReceiptUsesSocketPeerAndExactRunIdentity(t *testing.T) {
	r := httptest.NewRequest("GET", "https://owned.test/?__medodpi_run=0123456789abcdef01234567", nil)
	r.RemoteAddr = "[2001:db8::1]:1234"
	r.Header.Set("X-Forwarded-For", "8.8.8.8")
	w := httptest.NewRecorder()
	receipt(w, r)
	if w.Code != 200 || w.Header().Get("X-Medo-Run-ID") != "0123456789abcdef01234567" || w.Header().Get("X-Medo-Peer-IP") != "2001:db8::1" {
		t.Fatal(w)
	}
	for _, run := range []string{"", strings.Repeat("a", 25), strings.Repeat("z", 24)} {
		r = httptest.NewRequest("GET", "https://owned.test/?__medodpi_run="+run, nil)
		w = httptest.NewRecorder()
		receipt(w, r)
		if w.Code != 400 || w.Header().Get("X-Medo-Peer-IP") != "" {
			t.Fatal("invalid receipt accepted", run)
		}
	}
}
