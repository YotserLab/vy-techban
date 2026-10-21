// Package httpapi is the inbound REST adapter for wallet-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/wallet-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/wallet-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})
	// Sibling services (charge, settlement) post entries and read
	// balances through internal routes; providerId is explicit because
	// internal callers are authenticated services, not JWT users.
	mux.HandleFunc("POST /internal/v1/entries", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProviderID  string `json:"providerId"`
			AccountID   string `json:"accountId"`
			Direction   string `json:"direction"`
			AmountCents int64  `json:"amountCents"`
			Reference   string `json:"reference"`
			PaymentID   string `json:"paymentId"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		e, err := svc.PostEntry(r.Context(), body.ProviderID, body.AccountID,
			body.Direction, body.AmountCents, body.Reference, body.PaymentID)
		writeCreated(w, "entry", e, err)
	})
	mux.HandleFunc("GET /internal/v1/accounts/{id}/balance", func(w http.ResponseWriter, r *http.Request) {
		bal, err := svc.Balance(r.Context(), r.URL.Query().Get("providerId"), r.PathValue("id"))
		writeResult(w, map[string]any{"balanceCents": bal}, err)
	})

	// ---- public (via gateway) ----
	mux.HandleFunc("GET /api/v1/wallet/accounts", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListAccounts(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"accounts": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/wallet/accounts", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				PersonID  string `json:"personId"`
				PartnerID string `json:"partnerId"`
				Kind      string `json:"kind"`
				Currency  string `json:"currency"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			a, err := svc.CreateAccount(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PersonID, body.PartnerID, body.Kind, body.Currency)
			writeCreated(w, "account", a, err)
		}))
	mux.HandleFunc("GET /api/v1/wallet/accounts/{id}/balance", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			bal, err := svc.Balance(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]any{"balanceCents": bal}, err)
		}))
	mux.HandleFunc("GET /api/v1/wallet/entries", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListEntries(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("accountId"))
			writeResult(w, map[string]any{"entries": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/wallet/entries", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AccountID   string `json:"accountId"`
				Direction   string `json:"direction"`
				AmountCents int64  `json:"amountCents"`
				Reference   string `json:"reference"`
				PaymentID   string `json:"paymentId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			e, err := svc.PostEntry(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.AccountID, body.Direction, body.AmountCents, body.Reference, body.PaymentID)
			writeCreated(w, "entry", e, err)
		}))

	// ---- scheduled payments ----
	mux.HandleFunc("GET /api/v1/scheduled-payments", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListScheduledPayments(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"scheduledPayments": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/scheduled-payments", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AccountID    string `json:"accountId"`
				Beneficiary  string `json:"beneficiary"`
				AmountCents  int64  `json:"amountCents"`
				ScheduledFor string `json:"scheduledFor"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			sp, err := svc.CreateScheduledPayment(r.Context(), c.ProviderID,
				body.AccountID, body.Beneficiary, body.AmountCents, body.ScheduledFor, c.UserID)
			writeCreated(w, "scheduledPayment", sp, err)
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
	case errors.Is(err, domain.ErrInsufficientBalance):
		platform.RespondError(w, http.StatusUnprocessableEntity, "insufficient balance")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
