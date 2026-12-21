package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"medodpi/internal/browser"
	"medodpi/internal/platform"
	"medodpi/internal/server"
)

func main() {
	exe, _ := os.Executable()
	root := flag.String("data", filepath.Join(filepath.Dir(exe), "data"), "local data directory")
	addr := flag.String("listen", "127.0.0.1:8787", "localhost listen address")
	openBrowser := flag.Bool("open", true, "open the dashboard in Firefox or the default browser")
	dev := flag.String("dev-origin", "", "optional exact Vite development origin")
	flag.Parse()
	host, _, e := net.SplitHostPort(*addr)
	if e != nil || host != "127.0.0.1" {
		log.Fatal("listen address must be 127.0.0.1:PORT")
	}
	s, e := server.New(*root)
	if e != nil {
		log.Fatal(e)
	}
	defer s.Close()
	s.DevOrigin = *dev
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	url := "http://" + *addr
	fmt.Printf("MedoDPI browser application: %s\nData remains local. Live capture starts only on request.\n", url)
	if *openBrowser {
		go func() {
			client := &http.Client{Timeout: 250 * time.Millisecond}
			ready := false
			for i := 0; i < 40; i++ {
				resp, e := client.Get(url + "/api/v1/health")
				if e == nil {
					resp.Body.Close()
					if resp.StatusCode == 200 {
						ready = true
						break
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
			if !ready {
				return
			}
			name, args := dashboardCommand(runtime.GOOS, url, browser.Discover())
			if err := platform.Command(context.Background(), name, args...).Run(); err != nil {
				log.Printf("Could not open the browser. Open %s in Firefox. %v", url, err)
			}
		}()
	}
	if e = s.Serve(ctx, *addr); e != nil {
		log.Fatal(e)
	}
}

// Opening the dashboard is independent of the browser experiment. Prefer
// Firefox without changing the desktop's default application or profile.
func dashboardCommand(goos, url string, installed []browser.Installed) (string, []string) {
	for _, candidate := range installed {
		if candidate.ID == "firefox" && candidate.Path != "" {
			return candidate.Path, []string{url}
		}
	}
	switch goos {
	case "windows":
		return "rundll32.exe", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		return "open", []string{url}
	default:
		return "xdg-open", []string{url}
	}
}
