package platform

import (
	"context"
	"errors"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// ErrOpenCircuit is returned when the circuit breaker short-circuits a
// call before it reaches the upstream. Callers should degrade (cached
// data, 503, queued retry) rather than hammer a sick dependency.
var ErrOpenCircuit = errors.New("upstream circuit open")

type breakerState int

const (
	breakerClosed breakerState = iota
	breakerOpen
	breakerHalfOpen
)

// Breaker is a per-upstream circuit breaker: `threshold` consecutive
// failures opens the circuit; after `cooldown` a single probe is let
// through (half-open) — success closes it, failure re-opens.
type Breaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	state     breakerState
	failures  int
	openedAt  time.Time
	probing   bool
}

// NewBreaker opens the circuit after `threshold` consecutive failures
// and stays open for `cooldown` before allowing a half-open probe.
func NewBreaker(threshold int, cooldown time.Duration) *Breaker {
	return &Breaker{threshold: threshold, cooldown: cooldown}
}

// Allow reports whether a call may proceed. While open (before the
// cooldown elapses) it returns false — the caller must not proceed.
func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case breakerOpen:
		if time.Since(b.openedAt) < b.cooldown || b.probing {
			return false
		}
		b.state, b.probing = breakerHalfOpen, true
		return true
	case breakerHalfOpen:
		return false // only one probe at a time
	}
	return true
}

// Success records a successful call: half-open closes the circuit.
func (b *Breaker) Success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state, b.failures, b.probing = breakerClosed, 0, false
}

// Failure records a failed call: reaching the threshold opens the
// circuit; a failed half-open probe re-opens it and restarts cooldown.
func (b *Breaker) Failure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	if b.state == breakerHalfOpen || b.failures >= b.threshold {
		b.state, b.openedAt, b.probing = breakerOpen, time.Now(), false
	}
}

// AbortProbe releases a half-open probe that ended without a countable
// outcome (e.g. a neutral error). Without it the probe flag wedges and
// the circuit never recovers — a transient outage becomes permanent
// degradation (found in chaos testing 2026-12: authn stuck 26min+).
func (b *Breaker) AbortProbe() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == breakerHalfOpen {
		b.state, b.probing = breakerOpen, false
	}
}

// State reports the current state ("closed", "open", "half-open").
func (b *Breaker) State() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case breakerOpen:
		return "open"
	case breakerHalfOpen:
		return "half-open"
	}
	return "closed"
}

var (
	upstreamCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "vyms_upstream_calls_total",
		Help: "Internal service-to-service calls by upstream and outcome.",
	}, []string{"upstream", "outcome"})
	upstreamCircuit = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "vyms_upstream_circuit_open",
		Help: "1 while the circuit to the upstream is open.",
	}, []string{"upstream"})
	registerMetricsOnce sync.Once
)

func registerResilienceMetrics() {
	registerMetricsOnce.Do(func() {
		prometheus.MustRegister(upstreamCalls, upstreamCircuit)
	})
}

// ResilientClient composes the shared HTTP transport with decorator
// wrappers for circuit breaking, bounded retries and logical-call metrics.
type ResilientClient struct {
	once        JSONTransport
	retried     JSONTransport
	retryPolicy *RetryPolicy
	breaker     *Breaker
	upstream    string
}

// NewResilientClient returns a client for calls to `upstream` (label
// used in metrics): 5s timeout, 3 attempts on retriable calls, breaker
// opens after 5 consecutive failures and cools down for 10s.
func NewResilientClient(upstream string) *ResilientClient {
	registerResilienceMetrics()
	return resilientWith(upstream, NewBreaker(5, 10*time.Second), HTTPClient())
}

// NewResilientClientWith is the injectable variant used in tests:
// same decorator chain, caller-provided breaker and HTTP client.
func NewResilientClientWith(upstream string, breaker *Breaker, hc *http.Client) *ResilientClient {
	registerResilienceMetrics()
	return resilientWith(upstream, breaker, hc)
}

func resilientWith(upstream string, breaker *Breaker, hc *http.Client) *ResilientClient {
	base := baseJSONTransport{http: hc}
	circuit := CircuitBreakerDecorator{wrapped: base, breaker: breaker}
	policy := &RetryPolicy{backoff: 100 * time.Millisecond}
	return &ResilientClient{
		once:        MetricsDecorator{wrapped: RetryDecorator{wrapped: circuit, attempts: 1, retryPolicy: policy}, upstream: upstream, breaker: breaker},
		retried:     MetricsDecorator{wrapped: RetryDecorator{wrapped: circuit, attempts: 3, retryPolicy: policy}, upstream: upstream, breaker: breaker},
		retryPolicy: policy,
		breaker:     breaker,
		upstream:    upstream,
	}
}

// DoJSON calls the upstream. GET/HEAD requests retry on transport
// errors and 5xx/429; other methods get a single attempt (side effects
// may not be idempotent) but still pass through the breaker.
func (rc *ResilientClient) DoJSON(ctx context.Context, method, url string, in, out any) error {
	if method == http.MethodGet || method == http.MethodHead {
		return rc.retried.DoJSON(ctx, method, url, in, out)
	}
	return rc.once.DoJSON(ctx, method, url, in, out)
}

// DoJSONIdempotent retries any method — use only when the call is
// idempotent by contract (e.g. an idempotency key or a deduplicated
// ledger posting).
func (rc *ResilientClient) DoJSONIdempotent(ctx context.Context, method, url string, in, out any) error {
	return rc.retried.DoJSON(ctx, method, url, in, out)
}

// retriable reports whether the failure is worth another attempt:
// transport errors, 5xx and 429 are; 4xx and context errors are not.
func retriable(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue.Status == http.StatusTooManyRequests || ue.Status >= 500
	}
	return true // transport-level failure
}

func jitteredBackoff(base time.Duration, attempt int) time.Duration {
	d := base << (attempt - 1)
	if d > 2*time.Second {
		d = 2 * time.Second
	}
	return d/2 + time.Duration(rand.Int63n(int64(d/2)+1))
}

func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
