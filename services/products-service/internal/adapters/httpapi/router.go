// Package httpapi is the inbound REST adapter for products-service.
package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/products-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/products-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- products ----
	mux.HandleFunc("GET /api/v1/products/quote", platform.RequireScope(jwtSecret, "catalog:read",
		func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			amount, _ := strconv.ParseInt(q.Get("amountCents"), 10, 64)
			quote, err := svc.QuoteProduct(r.Context(),
				q.Get("kind"), q.Get("personId"), amount)
			writeResult(w, map[string]any{"quote": quote}, err)
		}))
	mux.HandleFunc("GET /api/v1/products/contracts", platform.RequireScope(jwtSecret, "catalog:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListContracts(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("kind"))
			writeResult(w, map[string]any{"contracts": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/products/contracts", platform.RequireScope(jwtSecret, "catalog:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Kind         string `json:"kind"`
				PersonID     string `json:"personId"`
				ExternalRef  string `json:"externalRef"`
				PremiumCents *int64 `json:"premiumCents"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c, err := svc.CreateContract(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.Kind, body.PersonID, body.ExternalRef, body.PremiumCents)
			writeCreated(w, "contract", c, err)
		}))
	mux.HandleFunc("POST /api/v1/products/contracts/{id}/cancel", platform.RequireScope(jwtSecret, "catalog:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.CancelContract(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "cancelled"}, err)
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
	case errors.Is(err, domain.ErrInvalidTransition):
		platform.RespondError(w, http.StatusConflict, "invalid transition")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
