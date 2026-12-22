package domain

import (
	"context"
	"errors"
	"testing"
	"time"
)

// IAM-R14: 5 consecutive failures lock the provider+email key; during the
// window even correct credentials are rejected before any credential check.
func TestLoginLockoutAfterConsecutiveFailures(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	ctx := context.Background()
	now := time.Now().UTC()
	svc.throttle.now = func() time.Time { return now }

	for i := 0; i < loginMaxFailures; i++ {
		if _, err := svc.Login(ctx, "techban", "a@b.c", "bad", ""); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("attempt %d: expected ErrUnauthorized, got %v", i+1, err)
		}
	}
	// The lockout gate runs before credentials: the right password also 429s.
	if _, err := svc.Login(ctx, "techban", "a@b.c", "bad", ""); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("locked attempt: expected ErrTooManyAttempts, got %v", err)
	}
	if _, err := svc.Login(ctx, "techban", "a@b.c", "S3cret!pass", ""); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("locked correct password: expected ErrTooManyAttempts, got %v", err)
	}
	// After the window the key is usable again.
	now = now.Add(loginLockout + time.Second)
	if _, err := svc.Login(ctx, "techban", "a@b.c", "S3cret!pass", ""); err != nil {
		t.Fatalf("login after lockout: %v", err)
	}
}

// IAM-R14: a successful login clears the consecutive-failure counter.
func TestLoginSuccessResetsFailureCounter(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	ctx := context.Background()

	for i := 0; i < loginMaxFailures-1; i++ {
		if _, err := svc.Login(ctx, "techban", "a@b.c", "bad", ""); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if _, err := svc.Login(ctx, "techban", "a@b.c", "S3cret!pass", ""); err != nil {
		t.Fatalf("reset login: %v", err)
	}
	for i := 0; i < loginMaxFailures-1; i++ {
		if _, err := svc.Login(ctx, "techban", "a@b.c", "bad", ""); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("post-reset attempt %d: %v", i+1, err)
		}
	}
}

// IAM-R14: lockout is keyed per provider+email, so other accounts are unaffected.
func TestLoginLockoutIsScopedPerKey(t *testing.T) {
	svc, _, _ := seedService(t, "active")
	ctx := context.Background()

	for i := 0; i < loginMaxFailures; i++ {
		_, _ = svc.Login(ctx, "techban", "a@b.c", "bad", "")
	}
	if _, err := svc.Login(ctx, "techban", "other@b.c", "bad", ""); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("other key should still reach credential check, got %v", err)
	}
}
