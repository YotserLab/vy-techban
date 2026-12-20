// Package httpapi is the inbound REST adapter for charge-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- service-to-service (blocked at the edge by /internal/* rule) ----
	mux.HandleFunc("POST /internal/v1/payments", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProviderID     string `json:"providerId"`
			Method         string `json:"method"`
			AmountCents    int64  `json:"amountCents"`
			Currency       string `json:"currency"`
			ExternalID     string `json:"externalId"`
			IdempotencyKey string `json:"idempotencyKey"`
			PersonID       string `json:"personId"`
			PartnerID      string `json:"partnerId"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		p, replayed, err := svc.CreatePayment(r.Context(), body.ProviderID,
			body.PartnerID, body.PersonID, body.Method, body.AmountCents,
			body.Currency, body.ExternalID, body.IdempotencyKey)
		if writeErr(w, err) {
			return
		}
		platform.WriteJSON(w, http.StatusCreated, map[string]any{
			"payment": p, "replayed": replayed,
		})
	})

	mux.HandleFunc("GET /internal/v1/payments", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		list, err := svc.ListPayments(r.Context(), q.Get("providerId"), q.Get("status"))
		writeResult(w, map[string]any{"payments": list}, err)
	})

	// ---- payments ----
	mux.HandleFunc("GET /api/v1/payments", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListPayments(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("status"))
			writeResult(w, map[string]any{"payments": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/payments", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Method         string `json:"method"`
				AmountCents    int64  `json:"amountCents"`
				Currency       string `json:"currency"`
				ExternalID     string `json:"externalId"`
				IdempotencyKey string `json:"idempotencyKey"`
				PersonID       string `json:"personId"`
				PartnerID      string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			p, replayed, err := svc.CreatePayment(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.PersonID, body.Method, body.AmountCents,
				body.Currency, body.ExternalID, body.IdempotencyKey)
			if writeErr(w, err) {
				return
			}
			code := http.StatusCreated
			if replayed {
				code = http.StatusOK // idempotent replay
			}
			platform.WriteJSON(w, code, map[string]any{"payment": p, "replayed": replayed})
		}))
	mux.HandleFunc("GET /api/v1/payments/{id}", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			p, err := svc.GetPayment(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, p, err)
		}))
	mux.HandleFunc("POST /api/v1/payments/{id}/status", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Status string `json:"status"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.SetPaymentStatus(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"), body.Status)
			writeResult(w, map[string]string{"status": body.Status}, err)
		}))

	mux.HandleFunc("POST /api/v1/payments/queued", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Method         string `json:"method"`
				AmountCents    int64  `json:"amountCents"`
				Currency       string `json:"currency"`
				ExternalID     string `json:"externalId"`
				IdempotencyKey string `json:"idempotencyKey"`
				PersonID       string `json:"personId"`
				PartnerID      string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			receipt, err := svc.EnqueueTransaction(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.PartnerID, body.PersonID, body.Method, body.AmountCents,
				body.Currency, body.ExternalID, body.IdempotencyKey)
			if writeErr(w, err) {
				return
			}
			platform.WriteJSON(w, http.StatusAccepted, map[string]any{"command": receipt})
		}))
	mux.HandleFunc("POST /api/v1/payments/{id}/refunds", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				IdempotencyKey string `json:"idempotencyKey"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			receipt, err := svc.EnqueueRefund(r.Context(), platform.ClaimsFrom(r).ProviderID,
				r.PathValue("id"), body.IdempotencyKey)
			if writeErr(w, err) {
				return
			}
			platform.WriteJSON(w, http.StatusAccepted, map[string]any{"command": receipt})
		}))

	// ---- captures ----
	mux.HandleFunc("GET /api/v1/captures", platform.RequireScope(jwtSecret, "payments:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListCaptures(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("personId"))
			writeResult(w, map[string]any{"captures": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/captures", platform.RequireScope(jwtSecret, "payments:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				TerminalID     string `json:"terminalId"`
				Method         string `json:"method"`
				AmountCents    int64  `json:"amountCents"`
				Currency       string `json:"currency"`
				Channel        string `json:"channel"`
				IdempotencyKey string `json:"idempotencyKey"`
				PersonID       string `json:"personId"`
				PartnerID      string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			p, c, replayed, err := svc.CapturePayment(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.TerminalID, body.PartnerID, body.PersonID, body.Method, body.AmountCents,
				body.Currency, body.Channel, body.IdempotencyKey)
			if writeErr(w, err) {
				return
			}
			code := http.StatusCreated
			if replayed {
				code = http.StatusOK
			}
			platform.WriteJSON(w, code, map[string]any{
				"payment": p, "capture": c, "replayed": replayed,
			})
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
	case errors.Is(err, domain.ErrInvalidTransition):
		platform.RespondError(w, http.StatusConflict, "invalid transition")
	case errors.Is(err, domain.ErrUnavailable):
		platform.RespondError(w, http.StatusServiceUnavailable, "command bus unavailable")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
