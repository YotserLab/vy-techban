package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBreakerOpensAndRecovers(t *testing.T) {
	b := NewBreaker(3, 50*time.Millisecond)
	if !b.Allow() {
		t.Fatal("closed breaker should allow")
	}
	for i := 0; i < 3; i++ {
		b.Failure()
	}
	if b.State() != "open" {
		t.Fatalf("state = %s, want open", b.State())
	}
	if b.Allow() {
		t.Fatal("open breaker should reject")
	}
	time.Sleep(60 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("cooled-down breaker should allow a probe")
	}
	if b.Allow() {
		t.Fatal("only one half-open probe at a time")
	}
	b.Success()
	if b.State() != "closed" {
		t.Fatalf("state = %s, want closed", b.State())
	}
}

func TestBreakerFailedProbeReopens(t *testing.T) {
	b := NewBreaker(1, 20*time.Millisecond)
	b.Failure()
	time.Sleep(30 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("probe should be allowed after cooldown")
	}
	b.Failure()
	if b.State() != "open" {
		t.Fatalf("failed probe should re-open, state = %s", b.State())
	}
	if b.Allow() {
		t.Fatal("re-opened breaker rejects during cooldown")
	}
}

func TestResilientClientRetriesTransientFailures(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&calls, 1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()

	rc := NewResilientClient("test")
	var out struct{ Ok bool }
	if err := rc.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, &out); err != nil {
		t.Fatalf("DoJSON: %v", err)
	}
	if !out.Ok || calls != 3 {
		t.Fatalf("calls = %d out = %+v, want 3 attempts then success", calls, out)
	}
}

func TestResilientClientDoesNotRetry4xx(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	rc := NewResilientClient("test")
	err := rc.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, nil)
	var ue *UpstreamError
	if !errors.As(err, &ue) || ue.Status != http.StatusNotFound {
		t.Fatalf("err = %v, want UpstreamError 404", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (4xx not retried)", calls)
	}
}

func TestResilientClientPostDoesNotRetryByDefault(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	rc := NewResilientClient("test")
	rc.retryPolicy.backoff = time.Millisecond
	_ = rc.DoJSON(context.Background(), http.MethodPost, srv.URL, map[string]int{"a": 1}, nil)
	if calls != 1 {
		t.Fatalf("POST calls = %d, want 1 (not assumed idempotent)", calls)
	}
	_ = rc.DoJSONIdempotent(context.Background(), http.MethodPost, srv.URL, map[string]int{"a": 1}, nil)
	if calls < 2 {
		t.Fatalf("idempotent POST calls = %d, want retries", calls)
	}
}

func TestResilientClientOpenCircuitShortCircuits(t *testing.T) {
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	rc := NewResilientClient("test")
	rc.retryPolicy.backoff = time.Millisecond
	for i := 0; i < 5; i++ { // breaker threshold
		_ = rc.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, nil)
	}
	before := atomic.LoadInt64(&calls)
	err := rc.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, nil)
	if !errors.Is(err, ErrOpenCircuit) {
		t.Fatalf("err = %v, want ErrOpenCircuit", err)
	}
	if atomic.LoadInt64(&calls) != before {
		t.Fatal("open circuit must not reach the upstream")
	}
}

type scriptedTransport struct {
	calls int
	err   error
}

func (t *scriptedTransport) DoJSON(ctx context.Context, method, url string, in, out any) error {
	t.calls++
	return t.err
}

// SET-R04
func TestResilienceDecoratorsComposeRetryAndCircuit(t *testing.T) {
	breaker := NewBreaker(2, 20*time.Millisecond)
	transport := &scriptedTransport{err: errors.New("transport down")}
	circuit := CircuitBreakerDecorator{wrapped: transport, breaker: breaker}
	policy := &RetryPolicy{backoff: time.Millisecond}
	retry := RetryDecorator{wrapped: circuit, attempts: 2, retryPolicy: policy}
	if err := retry.DoJSON(context.Background(), http.MethodGet, "http://example.invalid", nil, nil); err == nil {
		t.Fatal("expected transport error")
	}
	if transport.calls != 2 {
		t.Errorf("transport calls = %d, want 2 retry-bounded attempts", transport.calls)
	}
	if breaker.State() != "open" {
		t.Errorf("breaker state = %q, want open after bounded retriable failures", breaker.State())
	}
	before := transport.calls
	if err := retry.DoJSON(context.Background(), http.MethodGet, "http://example.invalid", nil, nil); !errors.Is(err, ErrOpenCircuit) {
		t.Fatalf("open circuit error = %v, want ErrOpenCircuit", err)
	}
	if transport.calls != before {
		t.Errorf("open circuit reached transport: calls %d -> %d", before, transport.calls)
	}
}

func TestBreakerProbeDeadlineDoesNotWedge(t *testing.T) {
	// regression: a half-open probe failing with a non-retriable error
	// (context deadline) left probing=true forever — the circuit never
	// probed again, turning a transient outage into permanent degradation.
	b := NewBreaker(1, 20*time.Millisecond)
	b.Failure() // open
	time.Sleep(30 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("probe should be allowed after cooldown")
	}
	// probe fails with a context deadline: must not wedge probing
	b.AbortProbe()
	time.Sleep(30 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("breaker must probe again after an aborted probe — probing wedged")
	}
	b.Success()
	if b.State() != "closed" {
		t.Fatalf("state = %s, want closed", b.State())
	}
}

func TestRetriableCountsDeadlineExceeded(t *testing.T) {
	// upstream slowness is a sickness signal: deadline errors must count
	// toward the breaker (only caller-cancel is neutral).
	if !retriable(context.DeadlineExceeded) {
		t.Fatal("context.DeadlineExceeded should be retriable/failure-worthy")
	}
	if retriable(context.Canceled) {
		t.Fatal("context.Canceled should stay neutral (caller went away)")
	}
}

func TestCircuitBreakerDecoratorReleasesProbeOnNeutralError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"nope"}`)
	}))
	defer srv.Close()

	breaker := NewBreaker(1, 20*time.Millisecond)
	client := NewResilientClientWith("test", breaker, srv.Client())
	ctx := context.Background()

	// open the circuit: force a transport failure against a dead server
	dead := NewResilientClientWith("test", breaker, &http.Client{Timeout: 100 * time.Millisecond})
	_ = dead.DoJSON(ctx, http.MethodGet, "http://127.0.0.1:1/x", nil, nil)
	if breaker.State() != "open" {
		t.Fatalf("state = %s, want open after transport failure", breaker.State())
	}
	time.Sleep(30 * time.Millisecond)
	// half-open probe gets a 404: non-retriable — probe must be released, not wedged
	var out map[string]any
	_ = client.DoJSON(ctx, http.MethodGet, srv.URL+"/x", nil, &out)
	time.Sleep(5 * time.Millisecond)
	// next probe must be allowed again (would be wedged before the fix)
	if breaker.probing {
		t.Fatal("probing still true after neutral probe error — wedge")
	}
}
