// Package httpapi is the inbound REST adapter for this service.
// Internal routes live under /internal/v1/ and must never be exposed by
// the api-gateway. Public routes under /api/v1/ should be wrapped with
// platform.RequireScope(jwtSecret, ...) as endpoints are added.
package httpapi

import (
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/ports"
)

// NewRouter mounts the service API.
func NewRouter(svc ports.Service, jwtSecret string) http.Handler {
	_ = jwtSecret // used by RequireScope on public routes
	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := svc.Status(r.Context())
		if err != nil {
			platform.RespondError(w, http.StatusServiceUnavailable, "dependency check failed")
			return
		}
		platform.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "deps": st})
	})
	return mux
}
