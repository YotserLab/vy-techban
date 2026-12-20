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
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/adapters/natsadapter"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/migrations"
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

	log := platform.NewLogger("notification-service")
	health := platform.NewHealth("notification-service")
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
			if nc, js, err := platform.ConnectNATS(ctx, url, "notification-service"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				err = platform.EnsureStream(ctx, js, "notification")
				if err != nil {
					log.Warn("stream provisioning failed", "err", err)
				}
				go (&platform.OutboxRelay{DB: db, JS: js, Log: log}).Run(ctx)
				jsCtx = js
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	shutdownTrace, err := platform.InitTracing(ctx, "notification-service", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	svc := domain.NewService(store)

	// First consumer service of the case: turn domain events from
	// sibling streams into notifications (EVENT_STREAMS, csv).
	if jsCtx != nil {
		streams := strings.Split(platform.Env("EVENT_STREAMS",
			"PROVIDER_EVENTS,PERSON_EVENTS,COMMERCIAL_EVENTS,EQUIPMENT_EVENTS,WHITELABEL_EVENTS"), ",")
		go natsadapter.NewConsumer(jsCtx, svc, streams, log).
			Run(ctx, platform.EnsureConsumer)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", httpapi.NewRouter(svc, jwtSecret))

	addr := ":" + platform.Env("PORT", "8133")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}
