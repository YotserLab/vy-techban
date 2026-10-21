// Package httpapi is the inbound REST adapter for commercial-service.
// /api/v1 routes require a JWT with the commercial scopes minted by
// authz-service; /internal routes are in-cluster only.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/commercial-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/commercial-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- representatives ----
	mux.HandleFunc("GET /api/v1/representatives", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListRepresentatives(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"representatives": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/representatives", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name      string `json:"name"`
				Code      string `json:"code"`
				PartnerID string `json:"partnerId"`
				UserID    string `json:"userId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			rep, err := svc.CreateRepresentative(r.Context(),
				platform.ClaimsFrom(r).ProviderID, body.PartnerID, body.UserID, body.Name, body.Code)
			writeCreated(w, "representative", rep, err)
		}))

	// ---- proposals ----
	mux.HandleFunc("GET /api/v1/proposals", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListProposals(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("status"))
			writeResult(w, map[string]any{"proposals": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/proposals", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Title       string `json:"title"`
				AmountCents *int64 `json:"amountCents"`
				PersonID    string `json:"personId"`
				PartnerID   string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			p, err := svc.CreateProposal(r.Context(), c.ProviderID, body.PartnerID,
				body.PersonID, body.Title, body.AmountCents, c.UserID)
			writeCreated(w, "proposal", p, err)
		}))
	mux.HandleFunc("POST /api/v1/proposals/{id}/decision", platform.RequireScope(jwtSecret, "commercial:approve",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Status string `json:"status"`
				Reason string `json:"reason"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			err := svc.DecideProposal(r.Context(), c.ProviderID,
				r.PathValue("id"), body.Status, c.UserID, body.Reason)
			writeResult(w, map[string]string{"status": body.Status}, err)
		}))

	// ---- tariffs ----
	mux.HandleFunc("GET /api/v1/tariffs", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListTariffs(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"tariffs": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/tariffs", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name       string `json:"name"`
				Level      int    `json:"level"`
				PercentBps int    `json:"percentBps"`
				FixedCents int    `json:"fixedCents"`
				Version    int    `json:"version"`
				PartnerID  string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			t, err := svc.CreateTariff(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.Name, body.Level, body.PercentBps, body.FixedCents, body.Version)
			writeCreated(w, "tariff", t, err)
		}))

	// ---- crm leads ----
	mux.HandleFunc("GET /api/v1/crm/leads", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListLeads(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("stage"))
			writeResult(w, map[string]any{"leads": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/crm/leads", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name      string `json:"name"`
				Region    string `json:"region"`
				Notes     string `json:"notes"`
				OwnerID   string `json:"ownerId"`
				PartnerID string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			l, err := svc.CreateLead(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.Name, body.Region, body.Notes, body.OwnerID)
			writeCreated(w, "lead", l, err)
		}))
	mux.HandleFunc("POST /api/v1/crm/leads/{id}/stage", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Stage string `json:"stage"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.SetLeadStage(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"), body.Stage)
			writeResult(w, map[string]string{"stage": body.Stage}, err)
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
	case errors.Is(err, domain.ErrInvalidTransition):
		platform.RespondError(w, http.StatusConflict, "invalid status transition")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
