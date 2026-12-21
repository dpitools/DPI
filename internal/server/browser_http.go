package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"medodpi/internal/experiment"
)

func browserHTTPAuthority(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// The hash describes the parsed browser request serialized canonically.
// The captured absolute-form request is independently parsed before execution.
func (b *browserRun) capturedHTTPRequest(plan experiment.BrowserHTTPPlan, client, server string) bool {
	for _, f := range b.s.Capture.Flows() {
		if f.Client != "["+targetHost(client)+"]:"+targetPort(client) || f.Server != "["+targetHost(server)+"]:"+targetPort(server) {
			continue
		}
		for _, stream := range f.Stream("first") {
			if stream.Direction != 0 || stream.Gaps > 0 || stream.Truncated {
				continue
			}
			raw, err := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
			if err != nil {
				continue
			}
			reader := bufio.NewReader(bytes.NewReader(raw))
			for attempts := 0; attempts < 64; attempts++ {
				req, err := http.ReadRequest(reader)
				if err != nil {
					break
				}
				expected, err := experiment.CalculateBrowserHTTP(b.c, req)
				if err == nil && bytes.Equal(expected.Original, plan.Original) {
					return true
				}
				_, _ = io.Copy(io.Discard, io.LimitReader(req.Body, 65536))
				_ = req.Body.Close()
			}
		}
	}
	return false
}

func (b *browserRun) handleBrowserHTTP(w http.ResponseWriter, r *http.Request) {
	selected, err := url.Parse(b.c.Browser.URL)
	if err != nil || r.URL == nil || r.URL.Scheme != "http" || r.URL.User != nil || !strings.EqualFold(browserHTTPAuthority(r.URL), browserHTTPAuthority(selected)) || !strings.EqualFold(browserHTTPAuthority(&url.URL{Scheme: "http", Host: r.Host}), browserHTTPAuthority(r.URL)) {
		http.Error(w, "Only the selected cleartext HTTP destination is authorized", http.StatusForbidden)
		return
	}
	plan, err := experiment.CalculateBrowserHTTP(b.c, r)
	if err == nil {
		err = experiment.ValidateBrowserHTTP(b.c, r, plan)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	b.mu.Lock()
	if b.stopping || len(b.tunnels) >= 256 {
		b.mu.Unlock()
		http.Error(w, "Experiment stopped", 503)
		return
	}
	b.workers.Add(1)
	first := !b.methodStarted
	b.methodStarted = true
	if first {
		b.captureTransition = true
	}
	b.mu.Unlock()
	defer b.workers.Done()
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "HTTP hijacking unavailable", 500)
		return
	}
	conn, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	if !b.ownTunnel(conn) {
		return
	}
	defer b.releaseTunnel(conn)
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	closeOnStop := contextClose(b.ctx, conn)
	defer closeOnStop()
	fail := func(e error) {
		if errors.Is(e, context.Canceled) {
			return
		}
		b.mu.Lock()
		closing := b.stopping || (b.ctx != nil && b.ctx.Err() != nil)
		b.mu.Unlock()
		if closing && errors.Is(e, net.ErrClosed) {
			return
		}
		b.connectionError(e)
		if first {
			if p, ok := b.ctx.Value(manualProxyKey{}).(*manualProxySession); ok {
				p.mu.Lock()
				p.errorText = e.Error()
				p.mu.Unlock()
				p.cancel()
			}
		}
	}
	if first {
		defer func() {
			b.mu.Lock()
			b.captureTransition = false
			b.mu.Unlock()
			b.processingOnce.Do(func() { close(b.processingReady) })
		}()
		if err = b.stopCapture(b.ctx); err != nil {
			fail(err)
			return
		}
		b.stage(0, "COMPLETED", "Captured the browser's cleartext proxy request")
		b.stage(1, "RUNNING", "Matching the parsed browser request against captured input")
		if !b.capturedHTTPRequest(plan, conn.RemoteAddr().String(), conn.LocalAddr().String()) {
			fail(fmt.Errorf("browser HTTP request not found in captured input stream"))
			return
		}
		b.stage(1, "COMPLETED", "Captured request matches the canonical method input")
		b.stage(2, "COMPLETED", "Calculated the selected operation on the actual HTTP request")
		b.stage(3, "COMPLETED", "Validated request destination, bounded output and method write boundaries")
		b.phase = "result"
		b.stage(4, "RUNNING", "Opening the selected direct or VPN HTTP path")
		if err = b.startCapture(b.ctx); err != nil {
			fail(err)
			return
		}
		b.mu.Lock()
		b.processingOK = true
		b.captureTransition = false
		b.mu.Unlock()
		b.processingOnce.Do(func() { close(b.processingReady) })
	} else {
		select {
		case <-b.ctx.Done():
			return
		case <-b.processingReady:
		}
		b.mu.Lock()
		ready := b.processingOK && !b.stopping
		b.mu.Unlock()
		if !ready {
			return
		}
	}
	upstream, err := b.dialUpstream(browserHTTPAuthority(selected))
	if err != nil {
		fail(err)
		return
	}
	if !b.ownTunnel(upstream) {
		return
	}
	defer b.releaseTunnel(upstream)
	stop := contextClose(b.ctx, upstream)
	defer stop()
	_ = upstream.SetDeadline(time.Now().Add(20 * time.Second))
	at := 0
	for _, n := range plan.WriteLengths {
		if err = writeBrowserBytes(upstream, plan.Candidate[at:at+n]); err != nil {
			fail(err)
			return
		}
		at += n
	}
	b.mu.Lock()
	b.httpPlans = append(b.httpPlans, plan)
	b.path.MethodInputSHA256 = plan.OriginalSHA256
	b.path.TrafficLayer = "BROWSER_CLEARTEXT_HTTP_BEFORE_VPN_ENCRYPTION"
	b.path.UpstreamConnected = true
	b.path.Connections = append(b.path.Connections, browserConnection{Target: browserHTTPAuthority(selected), Browser: conn.RemoteAddr().String(), Processing: conn.LocalAddr().String(), OutboundLocal: upstream.LocalAddr().String(), OutboundRemote: upstream.RemoteAddr().String(), InputSHA256: plan.OriginalSHA256, CandidateSHA256: plan.CandidateSHA256, BytesWritten: len(plan.Candidate)})
	b.r.Live.Outcome.Executed = "METHOD_EXECUTED"
	b.r.Live.Plans = append(b.r.Live.Plans, experiment.LiveMethodPlan{MethodID: b.c.Method, MethodName: b.r.Name, Variant: b.c.Variant, Protocol: "HTTP", ExecutionLocation: "authorized browser cleartext HTTP connection", Operation: "selected request transformation", Parameters: map[string]any{"HTTPPlan": plan}, Validated: true, EvidenceBoundary: "Input hash represents the canonical parsed browser request. Separate writes do not prove TCP segment boundaries. HTTPS requests are opaque."})
	b.publishLocked()
	b.mu.Unlock()
	if first {
		b.stage(4, "COMPLETED", "Method bytes submitted on the selected browser HTTP connection")
		b.stage(5, "RUNNING", "Capturing browser HTTP response traffic")
	}
	if b.c.Method == 27 {
		if err = relayBrowserH2Response(conn, upstream, r); err != nil {
			b.connectionError(err)
		}
		return
	}
	responseReq := r
	if b.c.Method == 24 && b.c.Variant == 5 {
		cloned := *r
		cloned.Method = http.MethodOptions
		responseReq = &cloned
	}
	response, err := readBrowserHTTPResponse(upstream, responseReq)
	if err != nil {
		b.connectionError(err)
		return
	}
	defer response.Body.Close()
	response.Close = true
	if err = response.Write(buffered); err == nil {
		err = buffered.Flush()
	}
	if err != nil {
		b.connectionError(err)
	}
}

// HTTP/1 informational responses can precede the final response. In
// particular, modern sites send 103 Early Hints; closing after the first header
// block loses the document and makes the browser report an empty response.
func readBrowserHTTPResponse(upstream io.Reader, request *http.Request) (*http.Response, error) {
	reader := bufio.NewReader(upstream)
	for informational := 0; ; informational++ {
		response, err := http.ReadResponse(reader, request)
		if err != nil {
			return nil, err
		}
		if response.StatusCode >= 200 || response.StatusCode == http.StatusSwitchingProtocols {
			return response, nil
		}
		_ = response.Body.Close()
		if informational >= 31 {
			return nil, fmt.Errorf("upstream sent too many informational responses")
		}
	}
}
