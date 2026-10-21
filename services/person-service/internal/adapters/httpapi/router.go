// Package httpapi is the inbound REST adapter for person-service.
// Internal routes are in-cluster only; /api/v1 routes require a JWT
// with the directory scopes minted by authz-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal ----
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})
	// Document lookup for sibling services (wallet, charge...).
	mux.HandleFunc("GET /internal/v1/persons/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, err := svc.GetPerson(r.Context(), r.URL.Query().Get("providerId"), r.PathValue("id"))
		writeResult(w, p, err)
	})

	// ---- public (via gateway, JWT required) ----
	mux.HandleFunc("GET /api/v1/persons", platform.RequireScope(jwtSecret, "directory:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListPersons(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("q"))
			writeResult(w, map[string]any{"persons": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/persons", platform.RequireScope(jwtSecret, "directory:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Kind     string `json:"kind"`
				Name     string `json:"name"`
				Document string `json:"document"`
				Email    string `json:"email"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			p, err := svc.CreatePerson(r.Context(), c.ProviderID, c.PartnerID,
				body.Kind, body.Name, body.Document, body.Email)
			writeCreated(w, "person", p, err)
		}))
	mux.HandleFunc("GET /api/v1/persons/{id}", platform.RequireScope(jwtSecret, "directory:read",
		func(w http.ResponseWriter, r *http.Request) {
			p, err := svc.GetPerson(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, p, err)
		}))
	mux.HandleFunc("GET /api/v1/persons/{id}/relationships", platform.RequireScope(jwtSecret, "directory:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListRelationships(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]any{"relationships": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/persons/relationships", platform.RequireScope(jwtSecret, "directory:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				PersonID  string `json:"personId"`
				RelatedID string `json:"relatedId"`
				Kind      string `json:"kind"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			rel, err := svc.AddRelationship(r.Context(),
				platform.ClaimsFrom(r).ProviderID, body.PersonID, body.RelatedID, body.Kind)
			writeCreated(w, "relationship", rel, err)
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
