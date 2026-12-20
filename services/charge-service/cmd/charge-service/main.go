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
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/adapters/natsadapter"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/migrations"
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

	log := platform.NewLogger("charge-service")
	health := platform.NewHealth("charge-service")
	jwtSecret := platform.Env("AUTHZ_JWT_SECRET", "")

	var store domain.Store
	var commandBus domain.CommandBus
	var startCommands func(*domain.CommandDispatcher)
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
			if nc, js, err := platform.ConnectNATS(ctx, url, "charge-service"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				// PAY-R15a: commands and payment events require the provisioned charge stream.
				if err := platform.EnsureStream(ctx, js, "charge"); err != nil {
					log.Warn("stream provisioning failed", "err", err)
				} else {
					commandBus = natsadapter.NewCommandBus(js)
					startCommands = func(dispatcher *domain.CommandDispatcher) {
						go natsadapter.NewCommandConsumer(js, dispatcher, log).Run(ctx)
					}
				}
				go (&platform.OutboxRelay{DB: db, JS: js, Log: log}).Run(ctx)
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	shutdownTrace, err := platform.InitTracing(ctx, "charge-service", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	svc := domain.NewServiceWithCommands(store, commandBus)
	if startCommands != nil {
		startCommands(domain.NewCommandDispatcher(svc))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", httpapi.NewRouter(svc, jwtSecret))

	addr := ":" + platform.Env("PORT", "8121")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}
