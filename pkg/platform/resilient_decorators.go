package platform

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// JSONTransport is the terminal operation wrapped by resilience decorators.
type JSONTransport interface {
	DoJSON(ctx context.Context, method, url string, in, out any) error
}

type baseJSONTransport struct {
	http *http.Client
}

func (t baseJSONTransport) DoJSON(ctx context.Context, method, url string, in, out any) error {
	return doJSONOnce(ctx, t.http, method, url, in, out)
}

// CircuitBreakerDecorator adds per-upstream circuit breaking around a
// transport. Non-retriable upstream answers do not count as breaker failures.
type CircuitBreakerDecorator struct {
	wrapped JSONTransport
	breaker *Breaker
}

func (d CircuitBreakerDecorator) DoJSON(ctx context.Context, method, url string, in, out any) error {
	// SET-R04
	if !d.breaker.Allow() {
		return ErrOpenCircuit
	}
	err := d.wrapped.DoJSON(ctx, method, url, in, out)
	if err == nil {
		d.breaker.Success()
		return nil
	}
	// SET-R04
	if retriable(err) {
		d.breaker.Failure()
	} else {
		d.breaker.AbortProbe()
	}
	return err
}

// RetryPolicy configures bounded retry behavior shared by retry decorators.
type RetryPolicy struct {
	backoff time.Duration
}

// RetryDecorator adds bounded retries around a transport. Circuit rejection
// is terminal because retrying cannot warm a sick upstream.
type RetryDecorator struct {
	wrapped     JSONTransport
	attempts    int
	retryPolicy *RetryPolicy
}

func (d RetryDecorator) DoJSON(ctx context.Context, method, url string, in, out any) error {
	var lastErr error
	for i := 0; i < d.attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(jitteredBackoff(d.retryPolicy.backoff, i)):
			}
		}
		lastErr = d.wrapped.DoJSON(ctx, method, url, in, out)
		if lastErr == nil {
			return nil
		}
		// SET-R04
		if errors.Is(lastErr, ErrOpenCircuit) || !retriable(lastErr) {
			return lastErr
		}
	}
	return lastErr
}

// MetricsDecorator records the logical outcome of the composed call once,
// regardless of how many retry attempts happened inside the chain.
type MetricsDecorator struct {
	wrapped  JSONTransport
	upstream string
	breaker  *Breaker
}

func (d MetricsDecorator) DoJSON(ctx context.Context, method, url string, in, out any) error {
	err := d.wrapped.DoJSON(ctx, method, url, in, out)
	if err == nil {
		upstreamCalls.WithLabelValues(d.upstream, "ok").Inc()
		upstreamCircuit.WithLabelValues(d.upstream).Set(0)
		return nil
	}
	// SET-R04
	if errors.Is(err, ErrOpenCircuit) {
		upstreamCalls.WithLabelValues(d.upstream, "circuit_rejected").Inc()
		upstreamCircuit.WithLabelValues(d.upstream).Set(1)
		return err
	}
	// SET-R04
	if !retriable(err) {
		upstreamCalls.WithLabelValues(d.upstream, "client_error").Inc()
		return err
	}
	upstreamCalls.WithLabelValues(d.upstream, "error").Inc()
	upstreamCircuit.WithLabelValues(d.upstream).Set(boolToFloat(d.breaker.State() == "open"))
	return err
}
