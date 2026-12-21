package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"medodpi/internal/browser"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
)

type manualProxyKey struct{}

// Only this session owns the background task. Closing a UI request or tab must
// not terminate Firefox's proxy, and STOP must wait for its sockets and capture.
type manualProxySession struct {
	mu                                 sync.Mutex
	id, runID, proxy, state, errorText string
	result                             *experiment.Result
	selection                          manualSelection
	progress                           json.RawMessage
	ready, done, finish                chan struct{}
	canFinish                          bool
	readyOnce                          sync.Once
	cancel                             context.CancelFunc
}

// Expose the submitted choice even while starting or after a UI reload. Never
// echo credentials, query strings, or the complete browser configuration here.
type manualSelection struct {
	Method, Variant                                 int
	Baseline, ObservationOnly                       bool
	Chain                                           []experiment.ChainStep
	Mode, Target, Interface, OutboundInterface, DOH string
}

func describeManualSelection(c experiment.Config) manualSelection {
	return manualSelection{Method: c.Method, Variant: c.Variant, Baseline: c.Browser.Baseline,
		ObservationOnly: c.Browser.ObservationOnly, Chain: c.Chain, Mode: c.Browser.Mode,
		Target: browser.RedactURL(c.Browser.URL), Interface: c.Browser.Interface,
		OutboundInterface: c.Browser.OutboundInterface, DOH: browser.RedactURL(c.Browser.DOHURL)}
}

func (p *manualProxySession) snapshot() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return map[string]any{"ID": p.id, "RunID": p.runID, "Proxy": p.proxy, "State": p.state, "Error": p.errorText, "Result": p.result, "Progress": p.progress, "Selection": p.selection}
}

func validateManualProxyStart(ctx context.Context, c experiment.Config) error {
	if err := validateBrowserRequestContext(ctx, c); err != nil {
		return err
	}
	compatibility, err := experiment.Validate(c)
	if err != nil {
		return err
	}
	if !compatibility.Available {
		return fmt.Errorf("browser requirements: %v", compatibility.Missing)
	}
	return nil
}

func (s *Server) manualProxyRoutes() {
	s.Mux.HandleFunc("GET /api/v1/live/browser/proxy/status", func(w http.ResponseWriter, r *http.Request) {
		s.manualProxyMu.Lock()
		p := s.manualProxy
		s.manualProxyMu.Unlock()
		if p == nil {
			respond(w, map[string]any{"State": "IDLE"})
			return
		}
		respond(w, p.snapshot())
	})
	s.Mux.HandleFunc("POST /api/v1/live/browser/proxy/start", func(w http.ResponseWriter, r *http.Request) {
		var c experiment.Config
		if !body(w, r, &c) {
			return
		}
		if c.Browser == nil || c.Browser.Browser != "manual" {
			failure(w, 400, fmt.Errorf("select the manual Firefox/browser proxy"))
			return
		}
		// Publish STARTING before tunnel preflight can block on DNS. STOP
		// must be able to cancel that lookup without waiting on this lock.
		s.manualProxyMu.Lock()
		previous := s.manualProxy
		if previous != nil {
			select {
			case <-previous.done:
			default:
				s.manualProxyMu.Unlock()
				failure(w, 409, fmt.Errorf("stop the existing browser proxy before changing methods"))
				return
			}
		}
		ctx, cancel := context.WithCancel(s.ctx)
		p := &manualProxySession{id: capture.ID(), state: "STARTING", ready: make(chan struct{}), done: make(chan struct{}), cancel: cancel, finish: make(chan struct{}), selection: describeManualSelection(c)}
		s.manualProxy = p
		s.manualProxyMu.Unlock()

		// Disconnecting before validation completes abandons the request.
		// Once accepted, the proxy belongs to the server and survives reloads.
		setup, cancelSetup := context.WithCancel(r.Context())
		stopSetup := context.AfterFunc(ctx, cancelSetup)
		err := validateManualProxyStart(setup, c)
		stopSetup()
		cancelSetup()
		p.mu.Lock()
		if err != nil || ctx.Err() != nil || r.Context().Err() != nil {
			stopped := ctx.Err() != nil
			p.state = "STOPPED"
			p.mu.Unlock()
			if !stopped {
				// An invalid request must not replace the previous report.
				s.manualProxyMu.Lock()
				s.manualProxy = previous
				s.manualProxyMu.Unlock()
			}
			cancel()
			close(p.done)
			if stopped {
				respond(w, p.snapshot())
			} else if err != nil {
				failure(w, 400, err)
			}
			return
		}
		p.proxy = "http://" + c.Browser.Listen
		p.selection = describeManualSelection(c)
		p.mu.Unlock()
		if c.TimeoutMS == 0 {
			c.TimeoutMS = 300000
		}
		go func() {
			defer close(p.done)
			defer cancel()
			result, err := s.runExperiment(context.WithValue(ctx, manualProxyKey{}, p), c)
			p.mu.Lock()
			// A stop can also reach the runner's second validation before it
			// creates a run. No blocked experiment was saved in that case.
			if p.state == "STOPPING" && errors.Is(err, context.Canceled) && result != nil && result.Execution == "LIVE_BLOCKED" {
				result, err = nil, nil
			}
			p.result, p.state = result, "STOPPED"
			if result != nil {
				p.runID = result.ID
				if result.Outcome != "CANCELLED" || p.errorText == "" && ctx.Err() == nil {
					p.errorText = result.Error
				}
			}
			if err != nil {
				p.errorText = err.Error()
			}
			if p.errorText != "" {
				p.state = "FAILED"
			}
			p.mu.Unlock()
			p.readyOnce.Do(func() { close(p.ready) })
		}()
		select {
		case <-p.ready:
			respond(w, p.snapshot())
		case <-r.Context().Done():
			return
		}
	})
	s.Mux.HandleFunc("POST /api/v1/live/browser/proxy/stop", func(w http.ResponseWriter, r *http.Request) {
		p, err := s.finishManualProxyContext(r.Context(), true)
		if err != nil {
			failure(w, http.StatusRequestTimeout, err)
			return
		}
		if p == nil {
			respond(w, map[string]any{"State": "IDLE"})
			return
		}
		respond(w, p.snapshot())
	})
}

func (s *Server) stopManualProxy() *manualProxySession {
	p, _ := s.stopManualProxyContext(context.Background())
	return p
}

func (s *Server) stopManualProxyContext(ctx context.Context) (*manualProxySession, error) {
	return s.finishManualProxyContext(ctx, false)
}

// The Firefox button finishes an observed connection, keeping the context
// alive for capture drain and analysis. Emergency STOP always cancels.
func (s *Server) finishManualProxyContext(ctx context.Context, save bool) (*manualProxySession, error) {
	s.manualProxyMu.Lock()
	p := s.manualProxy
	s.manualProxyMu.Unlock()
	if p != nil {
		select {
		case <-p.done:
			p.cancel()
			return p, nil
		default:
		}
		p.mu.Lock()
			if p.state != "STOPPED" && p.state != "FAILED" {
			if save && p.state == "RUNNING" && p.canFinish && p.finish != nil {
					select {
					case <-p.finish:
					default:
						close(p.finish)
					}
			} else {
				p.cancel()
			}
			p.state = "STOPPING"
		}
		p.mu.Unlock()
		select {
		case <-p.done:
		case <-ctx.Done():
			return p, ctx.Err()
		}
	}
	return p, nil
}

func (b *browserRun) observeManualProxy(ctx context.Context, address string) (browser.Result, error) {
	result := browser.Result{SessionID: b.path.BrowserSession, Browser: "manual", ProxyConfigured: true, ProfilePolicy: "User-configured browser; page-load telemetry is unavailable", Events: []browser.Event{{Name: "MANUAL_PROXY_READY", At: time.Now().UTC()}}}
	b.mu.Lock()
	b.telemetry = result
	b.path.LocalProxy = "http://" + address
	b.publishLocked()
	b.mu.Unlock()
	var finish <-chan struct{}
	if p, ok := ctx.Value(manualProxyKey{}).(*manualProxySession); ok {
		p.mu.Lock()
		if p.state == "STOPPING" || ctx.Err() != nil {
			p.mu.Unlock()
			return result, nil
		}
		finish = p.finish
		p.runID, p.proxy, p.state = b.r.ID, "http://"+address, "RUNNING"
		p.mu.Unlock()
		p.readyOnce.Do(func() { close(p.ready) })
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return result, nil
		case <-finish:
			return result, nil
		case <-ticker.C:
			b.mu.Lock()
			captureEnded := b.active && !b.captureTransition && b.s.Capture.Status().State != "capturing"
			b.mu.Unlock()
			if captureEnded {
				return result, fmt.Errorf("packet capture ended or reached its limit; stopping manual processing to preserve evidence")
			}
		}
	}
}
