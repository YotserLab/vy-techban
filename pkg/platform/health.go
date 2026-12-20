package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/version"
)

// Check probes a dependency; a nil error means the dependency is up.
type Check func(ctx context.Context) error

// Health serves /healthz (liveness, process-level) and /readyz (readiness,
// runs every registered check). Mount it on the service mux in main.
type Health struct {
	service string
	mu      sync.RWMutex
	checks  map[string]Check
}

func NewHealth(service string) *Health {
	return &Health{service: service, checks: map[string]Check{}}
}

// AddCheck registers a named readiness probe (e.g. "postgres", "nats").
func (h *Health) AddCheck(name string, c Check) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checks[name] = c
}

// Liveness is always 200 while the process runs.
func (h *Health) Liveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": h.service,
		"version": version.Version,
		"status":  "up",
	})
}

// Readiness runs all checks; any failure returns 503 with details.
func (h *Health) Readiness(w http.ResponseWriter, r *http.Request) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	failed := map[string]string{}
	for name, check := range h.checks {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		err := check(ctx)
		if err != nil {
			failed[name] = err.Error()
		}
		cancel()
	}
	status := http.StatusOK
	state := "ready"
	if len(failed) > 0 {
		status, state = http.StatusServiceUnavailable, "degraded"
	}
	writeJSON(w, status, map[string]any{
		"service": h.service,
		"version": version.Version,
		"status":  state,
		"failed":  failed,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
