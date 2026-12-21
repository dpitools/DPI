package browser

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type Installed struct{ ID, Name, Path, Integration, Reason string }
type Event struct {
	Name, RequestID, URL, ResourceType, Error string
	Protocol, RemoteIPAddress                 string
	RemotePort                                int
	At                                        time.Time
	Status                                    int
	ReceiptRun, ReceiptPeer                   string
}
type Result struct {
	MainDocumentProtocol, MainDocumentRemoteIPAddress      string
	MainDocumentRemotePort                                 int
	SessionID, Browser, ProfilePolicy, Error               string
	ProxyConfigured, MainDocumentLoaded, PageLoadCompleted bool
	MainDocumentResponseReceived                           bool
	MainDocumentStatus                                     int
	Events                                                 []Event
}

func firefoxPaths() []string {
	paths := []string{"firefox", "firefox-esr"}
	switch runtime.GOOS {
	case "linux":
		paths = append(paths, "/snap/bin/firefox")
	case "darwin":
		paths = append(paths, "/Applications/Firefox.app/Contents/MacOS/firefox")
	case "windows":
		for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if root := os.Getenv(key); filepath.IsAbs(root) {
				paths = append(paths, filepath.Join(root, "Mozilla Firefox", "firefox.exe"))
			}
		}
	}
	return paths
}

func Discover() []Installed {
	out := []Installed{}
	for _, v := range []struct {
		id, name string
		paths    []string
	}{
		{"firefox", "Firefox", firefoxPaths()},
		{"chrome", "Google Chrome", []string{"google-chrome", "google-chrome-stable"}},
		{"chromium", "Chromium", []string{"chromium", "chromium-browser", "/snap/bin/chromium"}},
	} {
		for _, path := range v.paths {
			resolved, err := exec.LookPath(path)
			if err != nil {
				continue
			}
			integration := "CHROMIUM_CDP"
			reason := ""
			if v.id == "firefox" {
				integration = "MANUAL_PROXY"
				reason = "Use Firefox with the local proxy. Verify the page in Firefox."
			}
			out = append(out, Installed{v.id, v.name, filepath.Clean(resolved), integration, reason})
			break
		}
	}
	return out
}

func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "[invalid URL]"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

type LaunchConfig struct {
	ID, SessionID, URL, Proxy, CertificateSPKI string
	QUICRelay                                  string
	Headless                                   bool
	OnEvent                                    func(Event)
}

func Run(ctx context.Context, c LaunchConfig) (Result, error) { return run(ctx, c) }
