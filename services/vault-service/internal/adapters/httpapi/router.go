// Package httpapi is the inbound REST adapter for vault-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/vault-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/vault-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})
	// Token resolution for sibling services (charge). Never public.
	mux.HandleFunc("GET /internal/v1/tokens/{token}", func(w http.ResponseWriter, r *http.Request) {
		t, err := svc.ResolveToken(r.Context(), r.PathValue("token"))
		writeResult(w, map[string]any{"token": t}, err)
	})

	// ---- vault ----
	mux.HandleFunc("GET /api/v1/vault/tokens", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListTokens(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"tokens": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/vault/tokens", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				PAN       string `json:"pan"`
				PartnerID string `json:"partnerId"`
				PersonID  string `json:"personId"`
				ExpMonth  int    `json:"expMonth"`
				ExpYear   int    `json:"expYear"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			t, err := svc.Tokenize(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.PersonID, body.PAN, body.ExpMonth, body.ExpYear)
			writeCreated(w, "token", t, err)
		}))
	mux.HandleFunc("DELETE /api/v1/vault/tokens/{id}", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.RevokeToken(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "revoked"}, err)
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
	case errors.Is(err, domain.ErrConflict):
		platform.RespondError(w, http.StatusConflict, "conflict")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
