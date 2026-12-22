package domain

import (
	"sync"
	"time"
)

// Login throttle parameters (IAM-R14): consecutive failures per
// provider+email key trigger a temporary lockout window.
const (
	loginMaxFailures = 5
	loginLockout     = 60 * time.Second
)

// loginThrottle is an in-memory consecutive-failure counter keyed by
// provider+email. It is deliberately process-local: a restart or a
// second replica resets the counters — the minimal control against
// unlimited password guessing, not a distributed rate limiter.
type loginThrottle struct {
	mu       sync.Mutex
	failures map[string]int
	locked   map[string]time.Time
	now      func() time.Time
}

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{
		failures: map[string]int{},
		locked:   map[string]time.Time{},
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// blocked reports whether the key is inside an active lockout window.
// Expired windows are lazily cleaned.
func (t *loginThrottle) blocked(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	until, ok := t.locked[key]
	if !ok {
		return false
	}
	if t.now().Before(until) {
		return true
	}
	delete(t.locked, key)
	delete(t.failures, key)
	return false
}

// fail records a failed attempt; reaching the threshold opens a lockout
// window and resets the consecutive counter.
func (t *loginThrottle) fail(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failures[key]++
	if t.failures[key] >= loginMaxFailures {
		t.locked[key] = t.now().Add(loginLockout)
		delete(t.failures, key)
	}
}

// reset clears the failure counter after a successful login.
func (t *loginThrottle) reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.failures, key)
}
