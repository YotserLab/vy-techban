package platform

import (
	"context"
	"testing"
	"time"
)

// EDG-R10: telemetry shutdown is bounded even when the caller passes a
// deadline-less context; a stuck flush must not block process exit.
func TestBoundedShutdownImposesDeadline(t *testing.T) {
	t.Setenv("OTEL_SHUTDOWN_TIMEOUT", "200ms")
	blocking := func(ctx context.Context) error {
		<-ctx.Done() // simulates OTLP flush waiting on a dead collector
		return ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- boundedShutdown(blocking)(context.Background()) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not return within the bounded deadline")
	}
}

func TestBoundedShutdownDefaultWhenEnvMissing(t *testing.T) {
	called := false
	quick := func(ctx context.Context) error {
		called = true
		if _, ok := ctx.Deadline(); !ok {
			t.Error("wrapped ctx must carry a deadline even when caller context has none")
		}
		return nil
	}
	if err := boundedShutdown(quick)(context.Background()); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !called {
		t.Fatal("inner shutdown was not invoked")
	}
}

func TestBoundedShutdownInvalidEnvFallsBack(t *testing.T) {
	t.Setenv("OTEL_SHUTDOWN_TIMEOUT", "não-é-duração")
	quick := func(ctx context.Context) error { return nil }
	if err := boundedShutdown(quick)(context.Background()); err != nil {
		t.Fatalf("invalid env must fall back to default, got err: %v", err)
	}
}
