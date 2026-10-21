// Package httpapi is the inbound REST adapter for settlement-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/settlement-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/settlement-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- receivables ----
	mux.HandleFunc("GET /api/v1/receivables", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListReceivables(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("status"))
			writeResult(w, map[string]any{"receivables": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/receivables", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AccountID   string `json:"accountId"`
				PaymentID   string `json:"paymentId"`
				AmountCents int64  `json:"amountCents"`
				DueDate     string `json:"dueDate"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			rec, err := svc.CreateReceivable(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.AccountID, body.PaymentID, body.AmountCents, body.DueDate)
			writeCreated(w, "receivable", rec, err)
		}))

	// ---- settlement runs ----
	mux.HandleFunc("GET /api/v1/settlements", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListRuns(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"runs": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/settlements/run", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				UpTo string `json:"upTo"`
			}
			_ = platform.DecodeJSON(r, &body) // optional body
			c := platform.ClaimsFrom(r)
			run, err := svc.RunSettlement(r.Context(), c.ProviderID, body.UpTo, c.UserID)
			writeCreated(w, "run", run, err)
		}))

	// ---- anticipations (simulation only) ----
	mux.HandleFunc("GET /api/v1/anticipations", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListAnticipations(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"anticipations": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/anticipations", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				ReceivableID   string `json:"receivableId"`
				RequestedCents int64  `json:"requestedCents"`
				FeeBps         int64  `json:"feeBps"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			a, err := svc.CreateAnticipation(r.Context(), platform.ClaimsFrom(r).ProviderID,
				body.ReceivableID, body.RequestedCents, body.FeeBps)
			writeCreated(w, "anticipation", a, err)
		}))

	// ---- reconciliation ----
	mux.HandleFunc("GET /api/v1/reconciliation", platform.RequireScope(jwtSecret, "wallet:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListReports(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"reports": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/reconciliation/run", platform.RequireScope(jwtSecret, "wallet:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Period string `json:"period"`
			}
			_ = platform.DecodeJSON(r, &body) // optional body
			c := platform.ClaimsFrom(r)
			rep, err := svc.RunReconciliation(r.Context(), c.ProviderID, body.Period, c.UserID)
			writeCreated(w, "report", rep, err)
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
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
