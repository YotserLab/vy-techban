package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/pkg/version"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/person-service/migrations"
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

	log := platform.NewLogger("person-service")
	health := platform.NewHealth("person-service")
	jwtSecret := platform.Env("AUTHZ_JWT_SECRET", "")

	var store domain.Store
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
			if nc, js, err := platform.ConnectNATS(ctx, url, "person-service"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				// Stream prefix must match the subject prefix used by
				// platform.InsertOutbox calls in the postgres adapter.
				prefix := strings.TrimSuffix("person-service", "-service")
				if err := platform.EnsureStream(ctx, js, prefix); err != nil {
					log.Warn("stream provisioning failed", "err", err)
				}
				go (&platform.OutboxRelay{DB: db, JS: js, Log: log}).Run(ctx)
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	var pub domain.Publisher // wire natsadapter.New(js) when the service emits events

	shutdownTrace, err := platform.InitTracing(ctx, "person-service", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	svc := domain.NewService(store, pub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", httpapi.NewRouter(svc, jwtSecret))

	addr := ":" + platform.Env("PORT", "8111")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}
