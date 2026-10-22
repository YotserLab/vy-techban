// Package httpapi is the inbound REST adapter for link-service.
// It includes the public token checkout: POST /api/v1/pay/{token}
// carries no JWT by design — the gateway's public allowlist lets it
// through, and the link token itself is the credential.
package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/link-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/link-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- payment links (authenticated) ----
	mux.HandleFunc("GET /api/v1/payment-links", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListLinks(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"links": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/payment-links", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Kind        string `json:"kind"`
				AmountCents int64  `json:"amountCents"`
				Currency    string `json:"currency"`
				Description string `json:"description"`
				MaxUses     *int64 `json:"maxUses"`
				ExpiresAt   string `json:"expiresAt"`
				PartnerID   string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			l, err := svc.CreateLink(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.Kind, body.AmountCents, body.Currency,
				body.Description, body.MaxUses, body.ExpiresAt)
			writeCreated(w, "link", l, err)
		}))
	mux.HandleFunc("POST /api/v1/payment-links/{id}/revoke", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.RevokeLink(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "revoked"}, err)
		}))
	mux.HandleFunc("GET /api/v1/payment-links/{id}/charges", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			ids, err := svc.ListCharges(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]any{"paymentIds": ids}, err)
		}))

	// ---- public checkout (no JWT — the token is the credential) ----
	// Preview lets the public checkout page render amount/description
	// before the payer commits. Deliberately leaks only display fields.
	mux.HandleFunc("GET /api/v1/pay/{token}", func(w http.ResponseWriter, r *http.Request) {
		l, err := svc.PreviewLink(r.Context(), r.PathValue("token"))
		switch {
		case errors.Is(err, domain.ErrNotFound):
			platform.RespondError(w, http.StatusNotFound, "link invalid or expired")
		case err != nil:
			platform.RespondError(w, http.StatusInternalServerError, "failed to load link")
		default:
			platform.WriteJSON(w, http.StatusOK, map[string]any{"link": map[string]any{
				"kind":        l.Kind,
				"amountCents": l.AmountCents,
				"currency":    l.Currency,
				"description": l.Description,
				"active":      l.Active,
				"maxUses":     l.MaxUses,
				"uses":        l.Uses,
				"expiresAt":   l.ExpiresAt,
			}})
		}
	})
	mux.HandleFunc("POST /api/v1/pay/{token}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Method         string `json:"method"`
			PersonID       string `json:"personId"`
			ExternalID     string `json:"externalId"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		if body.Method == "" {
			body.Method = "pix"
		}
		l, p, err := svc.PayByLink(r.Context(), r.PathValue("token"),
			body.PersonID, body.Method, body.ExternalID, body.IdempotencyKey)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			platform.RespondError(w, http.StatusNotFound, "link invalid or expired")
		case errors.Is(err, domain.ErrInvalidInput):
			platform.RespondError(w, http.StatusBadRequest, "link unavailable or invalid request")
		case err != nil:
			platform.RespondError(w, http.StatusInternalServerError, "failed to pay")
		default:
			platform.WriteJSON(w, http.StatusCreated, map[string]any{"payment": p, "link": l})
		}
	})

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
