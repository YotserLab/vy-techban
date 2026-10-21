// Package httpapi is the inbound REST adapter for whitelabel-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/whitelabel-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/whitelabel-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})
	// Brand lookup for sibling services (portal rendering, links).
	mux.HandleFunc("GET /internal/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		list, err := svc.ListSettings(r.Context(), q.Get("ownerKind"), q.Get("ownerId"))
		writeResult(w, map[string]any{"settings": list}, err)
	})

	// ---- settings ----
	mux.HandleFunc("GET /api/v1/settings", platform.RequireScope(jwtSecret, "settings:read",
		func(w http.ResponseWriter, r *http.Request) {
			c := platform.ClaimsFrom(r)
			list, err := svc.ListSettings(r.Context(), "provider", c.ProviderID)
			writeResult(w, map[string]any{"settings": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/settings", platform.RequireScope(jwtSecret, "settings:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			st, err := svc.UpsertSetting(r.Context(), "provider", c.ProviderID,
				body.Key, body.Value, c.UserID)
			writeCreated(w, "setting", st, err)
		}))
	mux.HandleFunc("GET /api/v1/settings/history", platform.RequireScope(jwtSecret, "settings:read",
		func(w http.ResponseWriter, r *http.Request) {
			c := platform.ClaimsFrom(r)
			list, err := svc.SettingHistory(r.Context(), "provider", c.ProviderID,
				r.URL.Query().Get("key"))
			writeResult(w, map[string]any{"history": list}, err)
		}))

	// ---- provider refs ----
	mux.HandleFunc("GET /api/v1/refs/{kind}", platform.RequireScope(jwtSecret, "settings:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListRefs(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("kind"))
			writeResult(w, map[string]any{"refs": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/refs/{kind}", platform.RequireScope(jwtSecret, "settings:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Code string `json:"code"`
				Name string `json:"name"`
				Meta string `json:"meta"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			ref, err := svc.CreateRef(r.Context(), platform.ClaimsFrom(r).ProviderID,
				r.PathValue("kind"), body.Code, body.Name, body.Meta)
			writeCreated(w, "ref", ref, err)
		}))
	mux.HandleFunc("PATCH /api/v1/refs/{kind}/{id}", platform.RequireScope(jwtSecret, "settings:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name   *string `json:"name"`
				Active *bool   `json:"active"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			ref, err := svc.UpdateRef(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"), body.Name, body.Active)
			writeResult(w, map[string]any{"ref": ref}, err)
		}))

	// ---- maintenance windows ----
	mux.HandleFunc("GET /api/v1/maintenance", platform.RequireScope(jwtSecret, "settings:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListWindows(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"windows": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/maintenance", platform.RequireScope(jwtSecret, "settings:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Title    string `json:"title"`
				StartsAt string `json:"startsAt"`
				EndsAt   string `json:"endsAt"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			wd, err := svc.CreateWindow(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.Title, body.StartsAt, body.EndsAt)
			writeCreated(w, "window", wd, err)
		}))
	mux.HandleFunc("POST /api/v1/maintenance/{id}/close", platform.RequireScope(jwtSecret, "settings:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.CloseWindow(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "closed"}, err)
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
