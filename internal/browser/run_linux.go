//go:build linux

package browser

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/websocket"
)

func snapChromiumLauncher(path string) bool {
	switch filepath.Clean(path) {
	case "/snap/bin/chromium", "/snap/bin/chromium-browser":
		return true
	}
	return false
}

func browserProfileRoot(path, home string) string {
	if snapChromiumLauncher(path) {
		return filepath.Join(home, "snap", "chromium", "common")
	}
	return ""
}

func disposableBrowserProfile(path string) (string, error) {
	root := ""
	if snapChromiumLauncher(path) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home for disposable Snap Chromium profile: %w", err)
		}
		// Snap's private /tmp is not the host /tmp. Its common directory is
		// readable by both processes, including DevToolsActivePort. Create a
		// fresh profile beside, never inside, the user's existing profile.
		root = browserProfileRoot(path, home)
		if err := os.MkdirAll(root, 0700); err != nil {
			return "", fmt.Errorf("create disposable Snap Chromium profile directory: %w", err)
		}
	}
	return os.MkdirTemp(root, "medodpi-browser-")
}

func run(ctx context.Context, c LaunchConfig) (Result, error) {
	out := Result{SessionID: c.SessionID, Browser: c.ID, ProfilePolicy: "Disposable profile; cookies, extensions and user settings are not imported", Events: []Event{}}
	if os.Geteuid() == 0 {
		return out, fmt.Errorf("launch MedoDPI as a normal user; browser sandbox is never disabled")
	}
	var path string
	for _, v := range Discover() {
		if v.ID == c.ID && v.Integration == "CHROMIUM_CDP" {
			path = v.Path
		}
	}
	if path == "" {
		return out, fmt.Errorf("selected browser has no installed supported DevTools integration")
	}
	proxy, err := url.Parse(c.Proxy)
	if c.QUICRelay == "" && (err != nil || proxy.Scheme != "http" || proxy.Hostname() != "127.0.0.1" || proxy.Port() == "" || proxy.User != nil) {
		return out, fmt.Errorf("browser requires the exact owned local processing proxy")
	}
	profile, err := disposableBrowserProfile(path)
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(profile)
	args := []string{"--user-data-dir=" + profile, "--remote-debugging-address=127.0.0.1", "--remote-allow-origins=http://127.0.0.1", "--remote-debugging-port=0", "--proxy-server=" + c.Proxy, "--proxy-bypass-list=<-loopback>", "--disable-quic", "--disable-background-networking", "--disable-component-update", "--no-first-run", "--no-default-browser-check", "about:blank"}
	if c.QUICRelay != "" {
		target, parseErr := url.Parse(c.URL)
		host, port, relayErr := net.SplitHostPort(c.QUICRelay)
		n, portErr := strconv.Atoi(port)
		if parseErr != nil || target.Scheme != "https" || target.Hostname() == "" || strings.ContainsAny(target.Hostname(), " ,:*[]") || relayErr != nil || host != "127.0.0.1" || portErr != nil || n < 1 || n > 65535 || c.Proxy != "" {
			return out, fmt.Errorf("QUIC browser requires an exact HTTPS DNS hostname and owned loopback UDP relay")
		}
		targetPort := target.Port()
		if targetPort == "" {
			targetPort = "443"
		}
		filtered := args[:0]
		for _, arg := range args {
			if strings.HasPrefix(arg, "--proxy-") || arg == "--disable-quic" {
				continue
			}
			filtered = append(filtered, arg)
		}
		args = append(filtered, "--no-proxy-server", "--enable-quic", "--origin-to-force-quic-on="+net.JoinHostPort(target.Hostname(), targetPort), "--host-resolver-rules=MAP "+net.JoinHostPort(target.Hostname(), targetPort)+" "+c.QUICRelay, "--quic-version=h3")
	}
	if c.Headless {
		args = append([]string{"--headless=new"}, args...)
	}
	if c.CertificateSPKI != "" {
		pin, e := base64.StdEncoding.DecodeString(c.CertificateSPKI)
		if e != nil || len(pin) != 32 {
			return out, fmt.Errorf("controlled endpoint SPKI pin must be one SHA256 digest")
		}
		args = append([]string{"--ignore-certificate-errors-spki-list=" + c.CertificateSPKI}, args...)
	}
	cmd := exec.Command(path, args...)
	// Packet capture may be launched with process-scoped ambient capabilities.
	// Never pass those privileges to the browser or weaken its sandbox.
	if status, e := os.ReadFile("/proc/self/status"); e == nil {
		for _, line := range strings.Split(string(status), "\n") {
			if strings.HasPrefix(line, "CapAmb:") && strings.TrimSpace(strings.TrimPrefix(line, "CapAmb:")) != "0000000000000000" {
				setpriv, e := exec.LookPath("setpriv")
				if e != nil {
					return out, fmt.Errorf("setpriv is required to drop capture capabilities before browser launch")
				}
				cmd = exec.Command(setpriv, append([]string{"--ambient-caps=-all", "--inh-caps=-all", path}, args...)...)
			}
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		return out, err
	}
	processDone := make(chan error, 1)
	go func() { processDone <- cmd.Wait() }()
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-processDone:
		case <-time.After(time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-processDone
		}
	}()
	port := ""
	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()
	readyDeadline := time.NewTimer(8 * time.Second)
	defer readyDeadline.Stop()
ready:
	for {
		file, e := os.Open(filepath.Join(profile, "DevToolsActivePort"))
		if e == nil {
			scanner := bufio.NewScanner(file)
			if scanner.Scan() {
				port = scanner.Text()
			}
			_ = file.Close()
			if n, e := strconv.Atoi(port); e == nil && n > 0 && n < 65536 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case e := <-processDone:
			processDone <- e
			return out, fmt.Errorf("browser exited before DevTools became ready")
		case <-readyDeadline.C:
			break ready
		case <-ticker.C:
		}
	}
	if port == "" {
		return out, fmt.Errorf("browser local DevTools endpoint did not become ready")
	}
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 2 * time.Second, Transport: transport}
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+port+"/json/list", nil)
	response, err := client.Do(req)
	if err != nil {
		return out, err
	}
	var pages []struct{ Type, WebSocketDebuggerURL string }
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&pages)
	_ = response.Body.Close()
	if err != nil {
		return out, err
	}
	var endpoint string
	for _, page := range pages {
		if page.Type == "page" {
			endpoint = page.WebSocketDebuggerURL
			break
		}
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "ws" || u.Host != "127.0.0.1:"+port {
		return out, fmt.Errorf("browser returned a nonlocal or missing debugging endpoint")
	}
	wsc, err := websocket.NewConfig(endpoint, "http://127.0.0.1")
	if err != nil {
		return out, err
	}
	wsc.Dialer = &net.Dialer{Timeout: 2 * time.Second}
	ws, err := websocket.DialConfig(wsc)
	if err != nil {
		return out, err
	}
	defer ws.Close()
	ws.MaxPayloadBytes = 2 << 20
	stop := context.AfterFunc(ctx, func() { _ = ws.Close() })
	defer stop()
	send := func(id int, method string, params any) error {
		return websocket.JSON.Send(ws, map[string]any{"id": id, "method": method, "params": params})
	}
	if err = send(1, "Network.enable", map[string]any{}); err != nil {
		return out, err
	}
	if err = send(2, "Page.enable", map[string]any{}); err != nil {
		return out, err
	}
	if err = send(5, "Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}); err != nil {
		return out, err
	}
	if err = send(3, "Network.setCacheDisabled", map[string]any{"cacheDisabled": true}); err != nil {
		return out, err
	}
	// CDP commands on this session are ordered; network/page telemetry is enabled
	// before navigation is requested, rather than inferred from socket traffic.
	if err = send(4, "Page.navigate", map[string]any{"url": c.URL}); err != nil {
		return out, err
	}
	out.ProxyConfigured = true
	emit := func(e Event) {
		e.At = time.Now().UTC()
		if len(out.Events) < 4096 {
			out.Events = append(out.Events, e)
		}
		if c.OnEvent != nil {
			c.OnEvent(e)
		}
	}
	emit(Event{Name: "NAVIGATION_STARTED", URL: RedactURL(c.URL)})
	navigationLoader := ""
	mainRequest := ""
	type cdpMessage struct {
		ID     int
		Method string
		Params json.RawMessage
		Error  json.RawMessage
		Result struct{ ErrorText, LoaderID string }
	}
	pending := []cdpMessage{}
	for {
		var message cdpMessage
		if navigationLoader != "" && len(pending) > 0 {
			message, pending = pending[0], pending[1:]
		} else if err = websocket.JSON.Receive(ws, &message); err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			return out, err
		}
		// Chromium can emit the document response before acknowledging
		// Page.navigate. Retain those events until its loader identity is known.
		if message.ID == 0 && navigationLoader == "" {
			if len(pending) >= 4096 {
				return out, fmt.Errorf("browser navigation event bound exceeded")
			}
			pending = append(pending, message)
			continue
		}
		if message.ID == 4 && message.Result.ErrorText != "" {
			emit(Event{Name: "RESOURCE_FAILED", Error: message.Result.ErrorText, ResourceType: "Document"})
			return out, fmt.Errorf("browser navigation failed: %s", message.Result.ErrorText)
		}
		if message.ID != 0 && len(message.Error) > 0 && string(message.Error) != "null" {
			return out, fmt.Errorf("browser control command %d failed", message.ID)
		}
		if message.ID == 4 {
			navigationLoader = message.Result.LoaderID
		}
		var p struct {
			RequestID, Type, ErrorText, LoaderID, Name string
			Request                                    struct{ URL string }
			Response                                   struct {
				URL                       string
				Protocol, RemoteIPAddress string
				RemotePort                int
				Status                    float64
				Headers                   map[string]any
			}
		}
		if json.Unmarshal(message.Params, &p) != nil {
			continue
		}
		e := Event{RequestID: p.RequestID, ResourceType: p.Type}
		switch message.Method {
		case "Network.requestWillBeSent":
			e.Name = "REQUEST_STARTED"
			e.URL = RedactURL(p.Request.URL)
		case "Network.responseReceived":
			e.Name = "RESPONSE_RECEIVED"
			e.URL = RedactURL(p.Response.URL)
			e.Status = int(p.Response.Status)
			e.Protocol, e.RemoteIPAddress, e.RemotePort = p.Response.Protocol, p.Response.RemoteIPAddress, p.Response.RemotePort
			for key, value := range p.Response.Headers {
				if text, ok := value.(string); ok {
					switch strings.ToLower(key) {
					case "x-medo-run-id":
						e.ReceiptRun = text
					case "x-medo-peer-ip":
						e.ReceiptPeer = text
					}
				}
			}
			if p.Type == "Document" && p.LoaderID == navigationLoader && navigationLoader != "" && p.Response.Status >= 200 && p.Response.Status <= 599 {
				mainRequest = p.RequestID
				out.MainDocumentResponseReceived = true
				out.MainDocumentProtocol, out.MainDocumentRemoteIPAddress, out.MainDocumentRemotePort = p.Response.Protocol, p.Response.RemoteIPAddress, p.Response.RemotePort
				out.MainDocumentStatus = int(p.Response.Status)
			}
		case "Network.loadingFailed":
			e.Name = "RESOURCE_FAILED"
			e.Error = p.ErrorText
		case "Network.loadingFinished":
			if mainRequest == "" || p.RequestID != mainRequest {
				continue
			}
			e.Name = "MAIN_DOCUMENT_LOADED"
			out.MainDocumentLoaded = true
		case "Page.lifecycleEvent":
			if p.LoaderID != navigationLoader || navigationLoader == "" || p.Name != "load" || !out.MainDocumentResponseReceived {
				continue
			}
			e.Name = "PAGE_LOAD_COMPLETED"
			out.PageLoadCompleted = true
			emit(e)
			if out.MainDocumentLoaded {
				return out, nil
			}
		default:
			continue
		}
		emit(e)
		if out.MainDocumentLoaded && out.PageLoadCompleted {
			return out, nil
		}
	}
}
