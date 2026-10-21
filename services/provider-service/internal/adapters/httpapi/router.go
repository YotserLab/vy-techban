// Package httpapi is the inbound REST adapter for provider-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/provider-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/provider-service/internal/ports"
)

// NewRouter mounts the service API. Internal routes are in-cluster only
// (bootstrap + service-to-service lookups); /api/v1 routes require JWT.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/providers/by-slug/{slug}", func(w http.ResponseWriter, r *http.Request) {
		p, err := svc.ProviderBySlug(r.Context(), r.PathValue("slug"))
		writeResult(w, p, err)
	})
	// Bootstrap provisioning: creates the root tenant for a new install.
	// Reachable only in-cluster; NetworkPolicy guards it under k8s.
	mux.HandleFunc("POST /internal/v1/providers", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		p, err := svc.CreateProvider(r.Context(), body.Slug, body.Name)
		writeCreated(w, "provider", p, err)
	})
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- public (via gateway) ----
	mux.HandleFunc("GET /api/v1/providers", platform.RequireScope(jwtSecret, "*",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListProviders(r.Context())
			writeResult(w, map[string]any{"providers": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/providers", platform.RequireScope(jwtSecret, "*",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			p, err := svc.CreateProvider(r.Context(), body.Slug, body.Name)
			writeCreated(w, "provider", p, err)
		}))
	mux.HandleFunc("GET /api/v1/partners", platform.RequireScope(jwtSecret, "partners:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListPartners(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"partners": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/partners", platform.RequireScope(jwtSecret, "partners:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			p, err := svc.CreatePartner(r.Context(), platform.ClaimsFrom(r).ProviderID, body.Slug, body.Name)
			writeCreated(w, "partner", p, err)
		}))
	mux.HandleFunc("PATCH /api/v1/partners/{id}/status", platform.RequireScope(jwtSecret, "partners:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Status string `json:"status"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.SetPartnerStatus(r.Context(), platform.ClaimsFrom(r).ProviderID, r.PathValue("id"), body.Status)
			writeResult(w, map[string]string{"status": "updated"}, err)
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
		platform.RespondError(w, http.StatusConflict, "already exists")
	case errors.Is(err, domain.ErrInvalidTransition):
		platform.RespondError(w, http.StatusConflict, "invalid status")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
