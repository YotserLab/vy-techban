package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/pkg/version"
	"github.com/yotserlab/vy-techban-ms/services/api-gateway/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/api-gateway/internal/adapters/realtime"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := platform.NewLogger("api-gateway")
	health := platform.NewHealth("api-gateway")

	// Upstream table: env-first so compose and k8s can inject service DNS.
	upstreams := map[string]string{
		"authn":        platform.Env("AUTHN_URL", "http://localhost:8101"),
		"authz":        platform.Env("AUTHZ_URL", "http://localhost:8102"),
		"provider":     platform.Env("PROVIDER_URL", "http://localhost:8110"),
		"person":       platform.Env("PERSON_URL", "http://localhost:8111"),
		"commercial":   platform.Env("COMMERCIAL_URL", "http://localhost:8112"),
		"equipment":    platform.Env("EQUIPMENT_URL", "http://localhost:8113"),
		"whitelabel":   platform.Env("WHITELABEL_URL", "http://localhost:8142"),
		"notification": platform.Env("NOTIFICATION_URL", "http://localhost:8133"),
		"wallet":       platform.Env("WALLET_URL", "http://localhost:8120"),
		"charge":       platform.Env("CHARGE_URL", "http://localhost:8121"),
		"debit":        platform.Env("DEBIT_URL", "http://localhost:8122"),
		"link":         platform.Env("LINK_URL", "http://localhost:8132"),
		"vault":        platform.Env("VAULT_URL", "http://localhost:8123"),
		"settlement":   platform.Env("SETTLEMENT_URL", "http://localhost:8140"),
		"benefits":     platform.Env("BENEFITS_URL", "http://localhost:8130"),
		"products":     platform.Env("PRODUCTS_URL", "http://localhost:8131"),
		"audit":        platform.Env("AUDIT_URL", "http://localhost:8141"),
	}
	jwtSecret := platform.Env("AUTHZ_JWT_SECRET", "")
	if jwtSecret == "" {
		log.Warn("AUTHZ_JWT_SECRET empty: protected routes will 401")
	}

	shutdownTrace, err := platform.InitTracing(ctx, "api-gateway", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	router := httpapi.NewRouter(upstreams, jwtSecret, log)

	// Realtime fan-out: optional — the gateway still serves HTTP when
	// NATS is unreachable (readiness reports it via its own checks).
	var hub *realtime.Hub
	if natsURL := platform.Env("NATS_URL", ""); natsURL != "" {
		if nc, _, err := platform.ConnectNATS(ctx, natsURL, "api-gateway"); err != nil {
			log.Warn("nats unavailable, realtime disabled", "err", err)
		} else {
			hub = realtime.NewHub(log)
			if err := hub.Start(ctx, nc); err != nil {
				log.Warn("realtime subscription failed", "err", err)
				hub = nil
			}
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/realtime", func(w http.ResponseWriter, r *http.Request) {
		// Browsers cannot set Authorization on the WS upgrade, so the
		// token travels as a query parameter on this endpoint only.
		if hub == nil {
			platform.RespondError(w, http.StatusServiceUnavailable, "realtime unavailable")
			return
		}
		claims, err := platform.ParseToken(jwtSecret, r.URL.Query().Get("token"))
		if err != nil {
			platform.RespondError(w, http.StatusUnauthorized, "missing or invalid token")
			return
		}
		hub.ServeWS(w, r, claims.ProviderID)
	})
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/api/", router)
	// Public checkout page for payment links — served before the SPA
	// handler so /pay/{token} never falls back to an app index.
	mux.HandleFunc("GET /pay/", httpapi.Checkout)

	// Optional same-origin SPA: WEB_DIR points at a built frontend
	// (web/dist). Unknown non-/api paths fall back to index.html so
	// client-side routing works; when unset the gateway is API-only.
	if webDir := platform.Env("WEB_DIR", ""); webDir != "" {
		mux.Handle("/internal/", http.NotFoundHandler())
		mux.Handle("/", spaHandler(webDir))
		log.Info("serving SPA", "dir", webDir)
	} else {
		mux.Handle("/", router)
	}

	addr := ":" + platform.Env("PORT", "8080")
	log.Info("starting", "version", version.Version, "upstreams", len(upstreams))
	return platform.RunHTTP(ctx, addr, mux, log)
}

// spaHandler serves the built channel frontends: real files when they
// exist; otherwise the closest ancestor index.html (so /portal/x falls
// back to /portal/index.html, /app/x to /app/index.html, and anything
// else to the backoffice /index.html).
func spaHandler(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			fs.ServeHTTP(w, r)
			return
		}
		if _, err := os.Stat(dir + path); err != nil {
			r.URL.Path = spaFallback(dir, path)
		}
		fs.ServeHTTP(w, r)
	})
}

// spaFallback finds the deepest ancestor directory holding an
// index.html, so each channel app handles its own client-side routes.
func spaFallback(dir, path string) string {
	for p := path; p != "/" && p != "."; p = filepath.Dir(p) {
		if _, err := os.Stat(filepath.Join(dir, p, "index.html")); err == nil {
			return p + "/"
		}
	}
	return "/"
}
