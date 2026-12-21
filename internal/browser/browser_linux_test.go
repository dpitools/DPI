//go:build linux

package browser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapChromiumProfileDirectory(t *testing.T) {
	for _, tc := range []struct {
		path string
		snap bool
	}{
		{"/snap/bin/chromium", true},
		{"/snap/bin/chromium-browser", true},
		{"/usr/bin/chromium", false},
		{"/opt/chromium/chrome", false},
		{"/snap/bin/google-chrome", false},
		{"/snap/chromium/current/usr/lib/chromium-browser/chrome", false},
	} {
		if got := snapChromiumLauncher(tc.path); got != tc.snap {
			t.Fatalf("Snap detection for %q = %v", tc.path, got)
		}
		want := ""
		if tc.snap {
			want = "/home/example/snap/chromium/common"
		}
		if got := browserProfileRoot(tc.path, "/home/example"); got != want {
			t.Fatalf("profile root for %q = %q, want %q", tc.path, got, want)
		}
	}
}

func TestDiscoverPreservesExplicitChromiumExecutable(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "chromium")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, installed := range Discover() {
		if installed.ID == "chromium" {
			if installed.Path != executable || installed.Integration != "CHROMIUM_CDP" {
				t.Fatalf("explicit PATH executable replaced: %+v", installed)
			}
			return
		}
	}
	t.Fatal("explicit Chromium executable not discovered")
}

func TestDiscoverKeepsInstalledSnapLauncher(t *testing.T) {
	if _, err := os.Stat("/snap/bin/chromium"); err != nil {
		t.Skip("Snap Chromium is not installed")
	}
	t.Setenv("PATH", t.TempDir())
	for _, installed := range Discover() {
		if installed.ID == "chromium" {
			if installed.Path != "/snap/bin/chromium" {
				t.Fatalf("installed Snap launcher replaced: %+v", installed)
			}
			return
		}
	}
	t.Fatal("installed Snap Chromium launcher not discovered")
}

func TestDiscoverPrefersManualFirefox(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"firefox-esr", "chromium", "google-chrome"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	browsers := Discover()
	if len(browsers) != 3 || browsers[0].ID != "firefox" || browsers[0].Integration != "MANUAL_PROXY" || browsers[0].Path != filepath.Join(dir, "firefox-esr") {
		t.Fatal(browsers)
	}
}
