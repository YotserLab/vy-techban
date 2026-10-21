// Package httpapi is the inbound REST adapter for notification-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- notifications ----
	mux.HandleFunc("GET /api/v1/notifications", platform.RequireScope(jwtSecret, "notifications:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListNotifications(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"notifications": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/notifications", platform.RequireScope(jwtSecret, "notifications:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Channel   string `json:"channel"`
				Recipient string `json:"recipient"`
				Subject   string `json:"subject"`
				Body      string `json:"body"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			n, err := svc.CreateNotification(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.Channel, body.Recipient, body.Subject, body.Body)
			writeCreated(w, "notification", n, err)
		}))
	mux.HandleFunc("POST /api/v1/notifications/dispatch", platform.RequireScope(jwtSecret, "notifications:write",
		func(w http.ResponseWriter, r *http.Request) {
			n, err := svc.DispatchPending(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"dispatched": n}, err)
		}))

	return mux
}

func writeCreated(w http.ResponseWriter, key string, v any, err error) {
	if writeErr(w, err) {
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{key: v})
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
