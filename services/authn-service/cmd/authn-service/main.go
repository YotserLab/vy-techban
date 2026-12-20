package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/pkg/version"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/adapters/upstream"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/migrations"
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

	log := platform.NewLogger("authn-service")
	health := platform.NewHealth("authn-service")
	jwtSecret := platform.Env("AUTHZ_JWT_SECRET", "")

	var store domain.Store
	var minter domain.TokenMinter
	var providers domain.ProviderDirectory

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
			if nc, js, err := platform.ConnectNATS(ctx, url, "authn-service"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				err = platform.EnsureStream(ctx, js, "authn")
				if err != nil {
					log.Warn("stream provisioning failed", "err", err)
				}
				go (&platform.OutboxRelay{DB: db, JS: js, Log: log}).Run(ctx)
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	// Upstream dependencies: provider resolves tenant slugs, authz mints
	// tokens. Both are synchronous dependencies of the login path.
	if url := platform.Env("PROVIDER_URL", ""); url != "" {
		providers = upstream.NewProviderDirectory(url)
		health.AddCheck("provider", upstreamCheck(providers))
	}
	if url := platform.Env("AUTHZ_URL", ""); url != "" {
		minter = upstream.NewTokenMinter(url)
	}

	shutdownTrace, err := platform.InitTracing(ctx, "authn-service", version.Version, log)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTrace(context.Background()) }()

	svc := domain.NewService(store, providers, minter)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health.Liveness)
	mux.HandleFunc("GET /readyz", health.Readiness)
	mux.Handle("GET /metrics", platform.Metrics())
	mux.Handle("/", httpapi.NewRouter(svc, jwtSecret))

	addr := ":" + platform.Env("PORT", "8101")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}

// upstreamCheck probes the provider-service resolution path cheaply by
// asking for a slug that cannot exist; a 404 means the service is up.
func upstreamCheck(d domain.ProviderDirectory) platform.Check {
	return func(ctx context.Context) error {
		_, err := d.ResolveSlug(ctx, "__health__")
		var ue *platform.UpstreamError
		if err != nil && (!errors.As(err, &ue) || ue.Status != http.StatusNotFound) {
			return err
		}
		return nil
	}
}
