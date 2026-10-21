// Package httpapi is the inbound REST adapter for debit-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/debit-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/debit-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- recurring debits ----
	mux.HandleFunc("GET /api/v1/recurring-debits", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListRecurringDebits(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("personId"))
			writeResult(w, map[string]any{"debits": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/recurring-debits", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				PersonID    string `json:"personId"`
				PlanID      string `json:"planId"`
				AmountCents int64  `json:"amountCents"`
				DayOfMonth  int    `json:"dayOfMonth"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			d, err := svc.CreateRecurringDebit(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PersonID, body.PlanID, body.AmountCents, body.DayOfMonth)
			writeCreated(w, "debit", d, err)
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
