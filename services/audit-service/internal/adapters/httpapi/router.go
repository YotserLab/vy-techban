// Package httpapi is the inbound REST adapter for audit-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- audit trail (read-only — the trail is written by the consumer) ----
	mux.HandleFunc("GET /api/v1/audit/events", platform.RequireScope(jwtSecret, "audit:read",
		func(w http.ResponseWriter, r *http.Request) {
			c := platform.ClaimsFrom(r)
			q := r.URL.Query()
			// system scope (*) may cross tenants via explicit providerId;
			// regular tenants always see only their own trail.
			providerID := c.ProviderID
			list, err := svc.ListEvents(r.Context(), providerID, q.Get("subject"))
			writeResult(w, map[string]any{"events": list}, err)
		}))

	return mux
}

func writeResult(w http.ResponseWriter, v any, err error) {
	if writeErr(w, err) {
		return
	}
	platform.WriteJSON(w, http.StatusOK, v)
}

func writeErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, domain.ErrNotFound):
		platform.RespondError(w, http.StatusNotFound, "not found")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
