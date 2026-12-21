package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"medodpi/internal/experiment"
	"medodpi/internal/storage"
)

func browserStopReportingResult() *experiment.Result {
	started := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	return &experiment.Result{
		ID: "browser-stop-reporting", Files: []string{"original.pcap"},
		Live: &experiment.LiveExecution{
			Pipeline: []experiment.PipelineStage{
				{Name: "CAPTURE", State: "COMPLETED", Detail: "Original PCAP retained", Started: started, Ended: started.Add(time.Second)},
				{Name: "EXECUTE", State: "RUNNING", Started: started.Add(time.Second)},
				{Name: "DISPLAY RESULTS", State: "PENDING"},
			},
			Captures: []experiment.LiveCapture{{Phase: "original", FileID: "original-pcap", Packets: 3, Bytes: 128}},
			Outcome:  experiment.LiveOutcome{Executed: "METHOD_EXECUTED", Transmitted: "NOT_OBSERVED"},
		},
	}
}

func persistBrowserStopReportingResult(t *testing.T, ctx context.Context, result *experiment.Result) *experiment.Result {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	b := &browserRun{s: &Server{Store: store, Experiments: &experiment.Manager{}}, r: result}
	if err := b.persistResult(ctx); err != nil {
		t.Fatal(err)
	}
	raw, err := store.Get("experiment", result.ID)
	if err != nil {
		t.Fatal(err)
	}
	var saved experiment.Result
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	return &saved
}

func assertBrowserStopReportingOutcome(t *testing.T, result *experiment.Result, outcome, cause string) {
	t.Helper()
	if result.Outcome != outcome || result.Classification != outcome || result.Live.Status != outcome || result.Error != cause {
		t.Fatalf("outcome=%q classification=%q status=%q error=%q; want %s, %q", result.Outcome, result.Classification, result.Live.Status, result.Error, outcome, cause)
	}
	want := browserStopReportingResult()
	if !reflect.DeepEqual(result.Files, want.Files) || !reflect.DeepEqual(result.Live.Captures, want.Live.Captures) || result.Live.Outcome != want.Live.Outcome || result.Live.Pipeline[0] != want.Live.Pipeline[0] {
		t.Fatalf("retained evidence changed: %+v", result)
	}
	if result.Ended.IsZero() || !result.Ended.Equal(result.Live.Ended) {
		t.Fatal("final result timestamps missing")
	}
	if !result.Live.Pipeline[1].Started.Equal(want.Live.Pipeline[1].Started) {
		t.Fatal("running stage lost its start time")
	}
	for _, stage := range result.Live.Pipeline[1:] {
		if stage.Ended.IsZero() || stage.State == "RUNNING" || stage.State == "PENDING" {
			t.Fatalf("unfinished stage: %+v", stage)
		}
	}
	for _, message := range result.Live.Errors {
		if strings.Contains(message, context.Canceled.Error()) {
			t.Fatalf("cleanup cancellation leaked into errors: %v", result.Live.Errors)
		}
	}
}

func TestBrowserStopReportingIntentionalStop(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
	}{
		{"manual observation ended", nil},
		{"canceled operation", context.Canceled},
		{"wrapped cancellation", fmt.Errorf("upstream stopped: %w", context.Canceled)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx = context.WithValue(ctx, manualProxyKey{}, &manualProxySession{})
			r := browserStopReportingResult()
			r.Assessment = experiment.Assessment{Outcome: "PASS", ApplicationSucceeded: true}
			cancel()
			finishBrowserResult(ctx, r, test.err)
			for _, result := range []*experiment.Result{r, persistBrowserStopReportingResult(t, ctx, r)} {
				assertBrowserStopReportingOutcome(t, result, "CANCELLED", "")
				if len(result.Live.Errors) != 0 || result.Assessment.Outcome != "CANCELLED" || result.Assessment.ApplicationSucceeded || !strings.Contains(result.Assessment.Detail, "stopped") || !strings.Contains(result.Assessment.Detail, "partial evidence") {
					t.Fatalf("STOP lost its partial-evidence explanation: %+v", result)
				}
				for _, stage := range result.Live.Pipeline[1:] {
					if stage.State != "CANCELLED" || stage.Detail != result.Assessment.Detail {
						t.Fatalf("STOP reported a failed stage: %+v", stage)
					}
				}
			}
		})
	}
}

func TestBrowserStopReportingIPv4FailureBeforeCleanupCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &manualProxySession{cancel: cancel}
	ctx = context.WithValue(ctx, manualProxyKey{}, p)
	r := browserStopReportingResult()
	b := &browserRun{ctx: ctx, s: &Server{Experiments: &experiment.Manager{}}, r: r}
	attempts := 0
	_, dialErr := dialBrowserIPv4(ctx, "tcp", []string{"192.0.2.1:443", "198.51.100.2:443"}, func(_ context.Context, network, address string) (net.Conn, error) {
		attempts++
		if network != "tcp4" {
			t.Fatalf("dial used %q", network)
		}
		return nil, fmt.Errorf("dial %s %s: connection refused", network, address)
	}, nil)
	if dialErr == nil || attempts != 2 || ctx.Err() != nil {
		t.Fatalf("expected IPv4 dial failure before cancellation: attempts=%d err=%v ctx=%v", attempts, dialErr, ctx.Err())
	}
	// Match handleCONNECT.fail: publish the failure, retain the fatal cause,
	// then cancel the session to close sockets and finish observation.
	b.connectionError(dialErr)
	p.mu.Lock()
	p.errorText = dialErr.Error()
	p.mu.Unlock()
	p.cancel()
	finishBrowserResult(ctx, r, ctx.Err())
	for _, result := range []*experiment.Result{r, persistBrowserStopReportingResult(t, ctx, r)} {
		assertBrowserStopReportingOutcome(t, result, "FAILED", dialErr.Error())
		if !reflect.DeepEqual(result.Live.Errors, []string{dialErr.Error()}) || result.Live.Pipeline[1].State != "FAILED" || result.Live.Pipeline[1].Detail != dialErr.Error() || result.Live.Pipeline[2].State != "BLOCKED" || !strings.Contains(result.Live.Pipeline[2].Detail, dialErr.Error()) {
			t.Fatalf("original dial cause was lost or duplicated: %+v", result)
		}
	}
}

func TestBrowserStopReportingFailuresAndDeadlines(t *testing.T) {
	for _, test := range []struct {
		name     string
		deadline bool
		err      error
		cause    string
	}{
		{"failure then cancellation", false, errors.New("upstream connection refused"), "upstream connection refused"},
		{"timeout then cancellation", false, fmt.Errorf("IPv4 dial: %w", context.DeadlineExceeded), "IPv4 dial: context deadline exceeded"},
		{"deadline without run error", true, nil, context.DeadlineExceeded.Error()},
		{"deadline with cleanup cancellation", true, context.Canceled, context.DeadlineExceeded.Error()},
	} {
		t.Run(test.name, func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			if test.deadline {
				ctx, cancel = context.WithDeadline(context.Background(), time.Time{})
			} else {
				ctx, cancel = context.WithCancel(context.Background())
				cancel()
			}
			defer cancel()
			r := browserStopReportingResult()
			finishBrowserResult(ctx, r, test.err)
			for _, result := range []*experiment.Result{r, persistBrowserStopReportingResult(t, ctx, r)} {
				assertBrowserStopReportingOutcome(t, result, "FAILED", test.cause)
				if !reflect.DeepEqual(result.Live.Errors, []string{test.cause}) || result.Live.Pipeline[1].State != "FAILED" || result.Live.Pipeline[2].State != "BLOCKED" {
					t.Fatalf("failure became cancellation: %+v", result)
				}
			}
		})
	}
}

func TestBrowserStopReportingDeadlineDuringSave(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Time{})
	defer cancel()
	r := browserStopReportingResult()
	r.Outcome, r.Classification, r.Live.Status = "COMPLETED", "COMPLETED", "COMPLETED"
	result := persistBrowserStopReportingResult(t, ctx, r)
	assertBrowserStopReportingOutcome(t, result, "FAILED", context.DeadlineExceeded.Error())
	if !reflect.DeepEqual(result.Live.Errors, []string{context.DeadlineExceeded.Error()}) || result.Live.Pipeline[1].State != "FAILED" || result.Live.Pipeline[2].State != "BLOCKED" {
		t.Fatalf("storage deadline became STOP: %+v", result)
	}
}
