// Package httpapi is the inbound REST adapter for equipment-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/equipment-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/equipment-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})
	// Terminal lookup for sibling services (charge captures).
	mux.HandleFunc("GET /internal/v1/terminals/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, err := svc.GetTerminal(r.Context(), r.URL.Query().Get("providerId"), r.PathValue("id"))
		writeResult(w, t, err)
	})

	// ---- assets ----
	mux.HandleFunc("GET /api/v1/assets", platform.RequireScope(jwtSecret, "assets:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListAssets(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("status"))
			writeResult(w, map[string]any{"assets": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/assets", platform.RequireScope(jwtSecret, "assets:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Kind      string `json:"kind"`
				Serial    string `json:"serial"`
				Model     string `json:"model"`
				PartnerID string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			a, err := svc.CreateAsset(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.Kind, body.Serial, body.Model)
			writeCreated(w, "asset", a, err)
		}))
	mux.HandleFunc("POST /api/v1/assets/{id}/status", platform.RequireScope(jwtSecret, "assets:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Status     string `json:"status"`
				AssignedTo string `json:"assignedTo"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.SetAssetStatus(r.Context(), platform.ClaimsFrom(r).ProviderID,
				r.PathValue("id"), body.Status, body.AssignedTo)
			writeResult(w, map[string]string{"status": body.Status}, err)
		}))

	// ---- terminals ----
	mux.HandleFunc("GET /api/v1/terminals", platform.RequireScope(jwtSecret, "assets:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListTerminals(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"terminals": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/terminals", platform.RequireScope(jwtSecret, "assets:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Label        string   `json:"label"`
				AssetID      string   `json:"assetId"`
				PartnerID    string   `json:"partnerId"`
				Capabilities []string `json:"capabilities"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			t, err := svc.CreateTerminal(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.AssetID, body.Label, body.Capabilities)
			writeCreated(w, "terminal", t, err)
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
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
