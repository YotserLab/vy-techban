// Package httpapi is the inbound REST adapter for benefits-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/benefits-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/benefits-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- points ----
	mux.HandleFunc("GET /api/v1/points", platform.RequireScope(jwtSecret, "points:read",
		func(w http.ResponseWriter, r *http.Request) {
			accID, bal, err := svc.PointsBalance(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("personId"))
			writeResult(w, map[string]any{"accountId": accID, "balance": bal}, err)
		}))
	mux.HandleFunc("POST /api/v1/points", platform.RequireScope(jwtSecret, "points:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AccountID string `json:"accountId"`
				PersonID  string `json:"personId"`
				Direction string `json:"direction"`
				Points    int64  `json:"points"`
				Reason    string `json:"reason"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			accountID := body.AccountID
			if accountID == "" {
				var err error
				accountID, _, err = svc.PointsBalance(r.Context(), c.ProviderID, body.PersonID)
				if err != nil {
					writeErr(w, err)
					return
				}
			}
			e, err := svc.PostPointsEntry(r.Context(), c.ProviderID,
				accountID, body.Direction, body.Points, body.Reason)
			writeCreated(w, "entry", e, err)
		}))

	// ---- plans ----
	mux.HandleFunc("GET /api/v1/plans", platform.RequireScope(jwtSecret, "commercial:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListPlans(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"plans": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/plans", platform.RequireScope(jwtSecret, "commercial:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name         string `json:"name"`
				Description  string `json:"description"`
				MonthlyCents int64  `json:"monthlyCents"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			p, err := svc.CreatePlan(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.Name, body.Description, body.MonthlyCents)
			writeCreated(w, "plan", p, err)
		}))

	// ---- marketplace ----
	mux.HandleFunc("GET /api/v1/marketplace", platform.RequireScope(jwtSecret, "catalog:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListOffers(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"offers": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/marketplace", platform.RequireScope(jwtSecret, "catalog:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				PartnerName string `json:"partnerName"`
				Title       string `json:"title"`
				Category    string `json:"category"`
				PointsCost  *int64 `json:"pointsCost"`
				PriceCents  *int64 `json:"priceCents"`
				Available   bool   `json:"available"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			o, err := svc.UpsertOffer(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerName, body.Title, body.Category,
				body.PointsCost, body.PriceCents, body.Available)
			writeCreated(w, "offer", o, err)
		}))

	// ---- offer consents (LGPD) ----
	mux.HandleFunc("GET /api/v1/marketplace/consents", platform.RequireScope(jwtSecret, "catalog:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListConsents(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("offerId"))
			writeResult(w, map[string]any{"consents": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/marketplace/consents", platform.RequireScope(jwtSecret, "catalog:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				OfferID  string `json:"offerId"`
				PersonID string `json:"personId"`
				Source   string `json:"source"`
				Granted  bool   `json:"granted"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c, err := svc.CreateConsent(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.OfferID, body.PersonID, body.Source, body.Granted)
			writeCreated(w, "consent", c, err)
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
	case errors.Is(err, domain.ErrInsufficientBalance):
		platform.RespondError(w, http.StatusUnprocessableEntity, "insufficient points")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
