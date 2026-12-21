package main

import (
	"slices"
	"testing"

	"medodpi/internal/browser"
)

func TestDashboardCommandPrefersFirefox(t *testing.T) {
	const url = "http://127.0.0.1:8787"
	installed := []browser.Installed{{ID: "chromium", Path: "/usr/bin/chromium"}, {ID: "firefox", Path: "/snap/bin/firefox"}}
	for _, tc := range []struct{ os, fallback string }{{"linux", "xdg-open"}, {"darwin", "open"}, {"windows", "rundll32.exe"}} {
		cmd, args := dashboardCommand(tc.os, url, installed)
		if cmd != "/snap/bin/firefox" || !slices.Equal(args, []string{url}) {
			t.Fatalf("wrong browser or dashboard URL %s %q", cmd, args)
		}
		cmd, args = dashboardCommand(tc.os, url, installed[:1])
		if cmd != tc.fallback || args[len(args)-1] != url {
			t.Fatalf("missing system browser fallback %s %q", cmd, args)
		}
	}
}
