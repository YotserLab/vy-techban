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

// ResilientClient wraps the shared HTTP client with retries
// (exponential backoff + jitter) and a circuit breaker scoped to one
// upstream. Metrics feed `vyms_upstream_calls_total` and
// `vyms_upstream_circuit_open`.
type ResilientClient struct {
	http     *http.Client
	breaker  *Breaker
	upstream string
	attempts int // max attempts for retriable calls
	backoff  time.Duration
}

// NewResilientClient returns a client for calls to `upstream` (label
// used in metrics): 5s timeout, 3 attempts on retriable calls, breaker
// opens after 5 consecutive failures and cools down for 10s.
func NewResilientClient(upstream string) *ResilientClient {
	registerResilienceMetrics()
	return &ResilientClient{
		http:     HTTPClient(),
		breaker:  NewBreaker(5, 10*time.Second),
		upstream: upstream,
		attempts: 3,
		backoff:  100 * time.Millisecond,
	}
}

// DoJSON calls the upstream. GET/HEAD requests retry on transport
// errors and 5xx/429; other methods get a single attempt (side effects
// may not be idempotent) but still pass through the breaker.
func (rc *ResilientClient) DoJSON(ctx context.Context, method, url string, in, out any) error {
	attempts := 1
	if method == http.MethodGet || method == http.MethodHead {
		attempts = rc.attempts
	}
	return rc.call(ctx, method, url, in, out, attempts)
}

// DoJSONIdempotent retries any method — use only when the call is
// idempotent by contract (e.g. an idempotency key or a deduplicated
// ledger posting).
func (rc *ResilientClient) DoJSONIdempotent(ctx context.Context, method, url string, in, out any) error {
	return rc.call(ctx, method, url, in, out, rc.attempts)
}

func (rc *ResilientClient) call(ctx context.Context, method, url string, in, out any, attempts int) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(jitteredBackoff(rc.backoff, i)):
			}
		}
		if !rc.breaker.Allow() {
			upstreamCalls.WithLabelValues(rc.upstream, "circuit_rejected").Inc()
			upstreamCircuit.WithLabelValues(rc.upstream).Set(1)
			return ErrOpenCircuit
		}
		lastErr = doJSONOnce(ctx, rc.http, method, url, in, out)
		if lastErr == nil {
			rc.breaker.Success()
			upstreamCalls.WithLabelValues(rc.upstream, "ok").Inc()
			upstreamCircuit.WithLabelValues(rc.upstream).Set(0)
			return nil
		}
		if !retriable(lastErr) {
			upstreamCalls.WithLabelValues(rc.upstream, "client_error").Inc()
			return lastErr // 4xx: upstream answered — count as healthy
		}
		rc.breaker.Failure()
	}
	upstreamCalls.WithLabelValues(rc.upstream, "error").Inc()
	upstreamCircuit.WithLabelValues(rc.upstream).Set(boolToFloat(rc.breaker.State() == "open"))
	return lastErr
}

// retriable reports whether the failure is worth another attempt:
// transport errors, 5xx and 429 are; 4xx and context errors are not.
func retriable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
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
