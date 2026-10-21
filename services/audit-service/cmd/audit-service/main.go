package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/pkg/version"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/adapters/natsadapter"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/migrations"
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

	log := platform.NewLogger("audit-service")
	health := platform.NewHealth("audit-service")
	jwtSecret := platform.Env("AUTHZ_JWT_SECRET", "")

	var store domain.Store
	var jsCtx jetstream.JetStream
	if dsn := platform.Env("DATABASE_URL", ""); dsn != "" {
		db, err := platform.OpenPostgres(ctx, dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		if err := platform.RunMigrations(ctx, db, migrations.FS); err != nil {
			return err
		}
		store = postgres.New(db)
		health.AddCheck("postgres", platform.PostgresCheck(db))

		if url := platform.Env("NATS_URL", ""); url != "" {
			if nc, js, err := platform.ConnectNATS(ctx, url, "audit-service"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				jsCtx = js
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	shutdownTrace, err := platform.InitTracing(ctx, "audit-service", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	svc := domain.NewService(store)

	// Audit consumes every sibling event stream into its immutable trail.
	// It must NOT consume AUDIT_EVENTS (self-loop) and does NOT emit
	// outbox events — the trail is terminal.
	if jsCtx != nil {
		streams := strings.Split(platform.Env("EVENT_STREAMS",
			"PROVIDER_EVENTS,PERSON_EVENTS,COMMERCIAL_EVENTS,EQUIPMENT_EVENTS,WHITELABEL_EVENTS,NOTIFICATION_EVENTS,WALLET_EVENTS,CHARGE_EVENTS,DEBIT_EVENTS,LINK_EVENTS,VAULT_EVENTS,SETTLEMENT_EVENTS,BENEFITS_EVENTS,PRODUCTS_EVENTS"), ",")
		go natsadapter.NewConsumer(jsCtx, svc, streams, log).
			Run(ctx, platform.EnsureConsumer)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", httpapi.NewRouter(svc, jwtSecret))

	addr := ":" + platform.Env("PORT", "8141")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}
