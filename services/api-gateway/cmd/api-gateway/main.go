package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/pkg/version"
	"github.com/yotserlab/vy-techban-ms/services/api-gateway/internal/adapters/httpapi"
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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", router)

	addr := ":" + platform.Env("PORT", "8080")
	log.Info("starting", "version", version.Version, "upstreams", len(upstreams))
	return platform.RunHTTP(ctx, addr, mux, log)
}
