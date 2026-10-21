// Package httpapi is the inbound REST adapter for authz-service.
//
// Internal routes (/internal/v1/) are reachable only in-cluster — the
// api-gateway never proxies them. Public routes (/api/v1/) require a JWT
// minted by this service (RequireScope validates signature + scope).
package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/authz-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/authz-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal (in-cluster only) ----
	mux.HandleFunc("POST /internal/v1/tokens", func(w http.ResponseWriter, r *http.Request) {
		var in domain.MintInput
		if err := platform.DecodeJSON(r, &in); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		res, err := svc.MintToken(r.Context(), in)
		writeResult(w, res, err)
	})
	mux.HandleFunc("GET /internal/v1/scopes", func(w http.ResponseWriter, r *http.Request) {
		scopes, err := svc.ScopesForRole(r.Context(), r.URL.Query().Get("role"))
		writeResult(w, map[string]any{"scopes": scopes}, err)
	})
	mux.HandleFunc("GET /internal/v1/grants/check", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ok, err := svc.CheckGrant(r.Context(),
			q.Get("providerId"), q.Get("userId"), q.Get("accountId"))
		writeResult(w, map[string]bool{"allowed": ok}, err)
	})
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- public (via gateway, JWT required) ----
	mux.HandleFunc("GET /api/v1/scopes", platform.RequireAuth(jwtSecret,
		func(w http.ResponseWriter, r *http.Request) {
			c := platform.ClaimsFrom(r)
			scopes, err := svc.ScopesForRole(r.Context(), c.Role)
			writeResult(w, map[string]any{"scopes": scopes}, err)
		}))
	mux.HandleFunc("POST /api/v1/grants", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				UserID    string `json:"userId"`
				AccountID string `json:"accountId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			g, err := svc.CreateGrant(r.Context(), platform.ClaimsFrom(r).ProviderID, body.UserID, body.AccountID)
			writeCreated(w, "grant", g, err)
		}))
	mux.HandleFunc("GET /api/v1/grants", platform.RequireScope(jwtSecret, "users:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListGrants(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("userId"))
			writeResult(w, map[string]any{"grants": list}, err)
		}))
	mux.HandleFunc("DELETE /api/v1/grants/{id}", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.RevokeGrant(r.Context(), platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			if errors.Is(err, domain.ErrNotFound) {
				platform.RespondError(w, http.StatusNotFound, "grant not found")
				return
			}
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
	case errors.Is(err, domain.ErrUnknownRole), errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, strings.ToLower(err.Error()))
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
