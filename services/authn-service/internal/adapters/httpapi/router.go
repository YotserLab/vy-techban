// Package httpapi is the inbound REST adapter for authn-service.
//
// Public routes reachable through the gateway:
//
//	POST /api/v1/auth/login            (no JWT — gateway allowlist)
//	GET  /api/v1/invites/{token}/resolve, POST /api/v1/invites/accept (no JWT)
//
// Everything else under /api/v1 requires a JWT minted by authz-service.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	mux := http.NewServeMux()

	// ---- internal (in-cluster only) ----
	mux.HandleFunc("POST /internal/v1/users", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Provider string `json:"provider"`
			Email    string `json:"email"`
			Name     string `json:"name"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		u, err := svc.BootstrapUser(r.Context(), body.Provider, body.Email, body.Name, body.Password, body.Role)
		writeCreated(w, "user", publicUser(u), err)
	})
	mux.HandleFunc("POST /internal/v1/introspect", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SessionID string `json:"sessionId"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		u, err := svc.Introspect(r.Context(), body.SessionID)
		if err != nil {
			writeResult(w, map[string]any{"active": false}, nil)
			return
		}
		writeResult(w, map[string]any{"active": true, "user": publicUser(u)}, nil)
	})
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		writeResult(w, map[string]any{"status": "ok", "deps": st}, err)
	})

	// ---- public, unauthenticated (gateway allowlist) ----
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Provider string `json:"provider"`
			Email    string `json:"email"`
			Password string `json:"password"`
			MFACode  string `json:"mfaCode"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		res, err := svc.Login(r.Context(), body.Provider, body.Email, body.Password, body.MFACode)
		if err != nil {
			writeErr(w, err)
			return
		}
		if res.MFARequired {
			platform.WriteJSON(w, http.StatusOK, map[string]any{"mfaRequired": true})
			return
		}
		platform.WriteJSON(w, http.StatusOK, map[string]any{
			"token": res.Token,
			"user":  publicUser(res.User),
		})
	})
	mux.HandleFunc("GET /api/v1/invites/{token}/resolve", func(w http.ResponseWriter, r *http.Request) {
		in, err := svc.ResolveInvite(r.Context(), r.PathValue("token"))
		if err != nil {
			writeErr(w, err)
			return
		}
		platform.WriteJSON(w, http.StatusOK, map[string]any{"invite": map[string]any{
			"email": in.Email, "role": in.Role, "expiresAt": in.ExpiresAt,
		}})
	})
	mux.HandleFunc("POST /api/v1/invites/accept", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token    string `json:"token"`
			Name     string `json:"name"`
			Password string `json:"password"`
		}
		if err := platform.DecodeJSON(r, &body); err != nil {
			platform.RespondError(w, http.StatusBadRequest, "invalid body")
			return
		}
		u, err := svc.AcceptInvite(r.Context(), body.Token, body.Name, body.Password)
		writeCreated(w, "user", publicUser(u), err)
	})

	// ---- public, JWT required ----
	mux.HandleFunc("GET /api/v1/auth/me", platform.RequireAuth(jwtSecret,
		func(w http.ResponseWriter, r *http.Request) {
			c := platform.ClaimsFrom(r)
			u, err := svc.GetUser(r.Context(), c.UserID)
			if err != nil {
				writeErr(w, err)
				return
			}
			platform.WriteJSON(w, http.StatusOK, map[string]any{
				"user": publicUser(u), "scopes": c.Scopes,
			})
		}))
	mux.HandleFunc("POST /api/v1/auth/logout", platform.RequireAuth(jwtSecret,
		func(w http.ResponseWriter, r *http.Request) {
			_ = svc.Logout(r.Context(), platform.ClaimsFrom(r).SessionID)
			platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
		}))
	mux.HandleFunc("POST /api/v1/auth/mfa/enroll", platform.RequireAuth(jwtSecret,
		func(w http.ResponseWriter, r *http.Request) {
			secret, err := svc.EnrollMFA(r.Context(), platform.ClaimsFrom(r).UserID)
			writeResult(w, map[string]string{"secret": secret}, err)
		}))
	mux.HandleFunc("POST /api/v1/auth/mfa/confirm", platform.RequireAuth(jwtSecret,
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Code string `json:"code"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.ConfirmMFA(r.Context(), platform.ClaimsFrom(r).UserID, body.Code)
			writeResult(w, map[string]string{"status": "enabled"}, err)
		}))

	mux.HandleFunc("GET /api/v1/users", platform.RequireScope(jwtSecret, "users:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListUsers(r.Context(),
				platform.ClaimsFrom(r).ProviderID, r.URL.Query().Get("q"))
			users := make([]map[string]any, 0, len(list))
			for i := range list {
				users = append(users, publicUser(&list[i]))
			}
			writeResult(w, map[string]any{"users": users}, err)
		}))
	mux.HandleFunc("POST /api/v1/users", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Email     string `json:"email"`
				Name      string `json:"name"`
				Password  string `json:"password"`
				Role      string `json:"role"`
				PartnerID string `json:"partnerId"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			u, err := svc.CreateUser(r.Context(), c.Role, c.ProviderID, body.PartnerID,
				body.Email, body.Name, body.Password, body.Role)
			writeCreated(w, "user", publicUser(u), err)
		}))
	mux.HandleFunc("POST /api/v1/users/{id}/status", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Status string `json:"status"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			err := svc.SetUserStatus(r.Context(), platform.ClaimsFrom(r).ProviderID, r.PathValue("id"), body.Status)
			writeResult(w, map[string]string{"status": "updated"}, err)
		}))
	mux.HandleFunc("POST /api/v1/users/{id}/sessions/revoke", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.RevokeUserSessions(r.Context(), platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "revoked"}, err)
		}))

	mux.HandleFunc("POST /api/v1/users/invites", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Email string `json:"email"`
				Role  string `json:"role"`
			}
			if err := platform.DecodeJSON(r, &body); err != nil {
				platform.RespondError(w, http.StatusBadRequest, "invalid body")
				return
			}
			c := platform.ClaimsFrom(r)
			in, err := svc.CreateInvite(r.Context(), c.ProviderID, body.Email, body.Role, c.UserID)
			writeCreated(w, "invite", in, err)
		}))
	mux.HandleFunc("GET /api/v1/users/invites", platform.RequireScope(jwtSecret, "users:read",
		func(w http.ResponseWriter, r *http.Request) {
			list, err := svc.ListInvites(r.Context(), platform.ClaimsFrom(r).ProviderID)
			writeResult(w, map[string]any{"invites": list}, err)
		}))
	mux.HandleFunc("POST /api/v1/invites/{id}/revoke", platform.RequireScope(jwtSecret, "users:write",
		func(w http.ResponseWriter, r *http.Request) {
			err := svc.RevokeInvite(r.Context(), platform.ClaimsFrom(r).ProviderID, r.PathValue("id"))
			writeResult(w, map[string]string{"status": "revoked"}, err)
		}))

	return mux
}

func publicUser(u *domain.User) map[string]any {
	if u == nil {
		return nil
	}
	return map[string]any{
		"id":         u.ID,
		"providerId": u.ProviderID,
		"partnerId":  u.PartnerID,
		"email":      u.Email,
		"name":       u.Name,
		"role":       u.Role,
		"status":     u.Status,
	}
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
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrInvalidTOTP):
		platform.RespondError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrTooManyAttempts):
		w.Header().Set("Retry-After", "60")
		platform.RespondError(w, http.StatusTooManyRequests, "too many attempts, try again later")
	case errors.Is(err, domain.ErrForbidden):
		platform.RespondError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, domain.ErrInviteInvalid):
		platform.RespondError(w, http.StatusGone, "invite not usable")
	case errors.Is(err, domain.ErrInvalidInput):
		platform.RespondError(w, http.StatusBadRequest, "invalid input")
	default:
		platform.RespondError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
