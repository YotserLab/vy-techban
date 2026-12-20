#!/usr/bin/env bash
# Scaffolds a hexagonal service skeleton: domain (owns driven ports) →
# ports (driving interface) → adapters. Includes embedded migrations,
# outbox table and readiness checks.
# Usage: scripts/new-service.sh <name> [default-port]
set -euo pipefail

NAME="${1:?usage: new-service.sh <name> [port]}"
PORT="${2:-8081}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SVC_DIR="$ROOT/services/$NAME"

if [ -d "$SVC_DIR" ]; then
  echo "service $NAME already exists" >&2
  exit 1
fi

mkdir -p "$SVC_DIR/cmd/$NAME" \
         "$SVC_DIR/internal/domain" \
         "$SVC_DIR/internal/ports" \
         "$SVC_DIR/internal/adapters/httpapi" \
         "$SVC_DIR/internal/adapters/postgres" \
         "$SVC_DIR/internal/adapters/natsadapter" \
         "$SVC_DIR/migrations"

# ---------- migrations (embedded) ----------
cat > "$SVC_DIR/migrations/migrations.go" <<'EOF'
// Package migrations embeds the SQL migrations applied at service start.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
EOF

cat > "$SVC_DIR/migrations/0001_init.sql" <<'EOF'
-- Initial schema for this bounded context.
-- outbox_events is required by platform.OutboxRelay (ADR-003).
CREATE TABLE IF NOT EXISTS outbox_events (
    id TEXT PRIMARY KEY,
    subject TEXT NOT NULL,
    payload TEXT NOT NULL,
    published_at TEXT,
    created_at TEXT NOT NULL
);
EOF

# ---------- domain ----------
cat > "$SVC_DIR/internal/domain/service.go" <<'EOF'
package domain

import "context"

// ---- driven ports (owned by the domain, implemented by adapters) ----

// Store is the driven port for persistence of this bounded context.
// Domain-specific methods are declared here; adapters/postgres implements.
type Store interface {
	Ping(ctx context.Context) error
}

// Publisher is the driven port for domain events (NATS JetStream).
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the driving port: the use cases of this bounded
// context. It orchestrates driven ports and holds no I/O concerns.
type Service struct {
	store Store
	pub   Publisher
}

func NewService(store Store, pub Publisher) *Service {
	return &Service{store: store, pub: pub}
}

// Status is a placeholder use case proving the wiring end to end.
func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}
EOF

# ---------- ports (driving) ----------
cat > "$SVC_DIR/internal/ports/ports.go" <<'EOF'
// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import "context"

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
}
EOF

# ---------- httpapi adapter ----------
cat > "$SVC_DIR/internal/adapters/httpapi/router.go" <<'EOF'
// Package httpapi is the inbound REST adapter for this service.
// Internal routes live under /internal/v1/ and must never be exposed by
// the api-gateway. Public routes under /api/v1/ should be wrapped with
// platform.RequireScope(jwtSecret, ...) as endpoints are added.
package httpapi

import (
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/__NAME__/internal/ports"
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
EOF

# ---------- postgres adapter ----------
cat > "$SVC_DIR/internal/adapters/postgres/store.go" <<'EOF'
// Package postgres implements the domain.Store driven port.
package postgres

import (
	"context"
	"database/sql"
)

// Store persists this bounded context in its own database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
EOF

# ---------- nats adapter ----------
cat > "$SVC_DIR/internal/adapters/natsadapter/publisher.go" <<'EOF'
// Package natsadapter implements the domain.Publisher driven port over
// NATS JetStream.
package natsadapter

import (
	"context"

	"github.com/nats-io/nats.go/jetstream"
)

// Publisher publishes domain events. Subject convention:
// <domain>.<entity>.<event> (e.g. charge.payment.captured).
type Publisher struct {
	js jetstream.JetStream
}

func New(js jetstream.JetStream) *Publisher {
	return &Publisher{js: js}
}

func (p *Publisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(ctx, subject, payload)
	return err
}
EOF

# ---------- main ----------
cat > "$SVC_DIR/cmd/$NAME/main.go" <<EOF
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
	"github.com/yotserlab/vy-techban-ms/services/$NAME/internal/adapters/httpapi"
	"github.com/yotserlab/vy-techban-ms/services/$NAME/internal/adapters/postgres"
	"github.com/yotserlab/vy-techban-ms/services/$NAME/internal/domain"
	"github.com/yotserlab/vy-techban-ms/services/$NAME/migrations"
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

	log := platform.NewLogger("$NAME")
	health := platform.NewHealth("$NAME")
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
			if nc, js, err := platform.ConnectNATS(ctx, url, "$NAME"); err == nil {
				defer nc.Close()
				health.AddCheck("nats", platform.NATSCheck(nc))
				// Stream prefix must match the subject prefix used by
				// platform.InsertOutbox calls in the postgres adapter.
				prefix := strings.TrimSuffix("$NAME", "-service")
				err := platform.EnsureStream(ctx, js, prefix)
				if err != nil {
					log.Warn("stream provisioning failed", "err", err)
				}
				go (&platform.OutboxRelay{DB: db, JS: js, Log: log}).Run(ctx)
			} else {
				log.Warn("nats unavailable, running without events", "err", err)
			}
		}
	}

	var pub domain.Publisher // wire natsadapter.New(js) when the service emits events

	shutdownTrace, err := platform.InitTracing(ctx, "$NAME", version.Version, log)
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

	addr := ":" + platform.Env("PORT", "$PORT")
	log.Info("starting", "version", version.Version)
	return platform.RunHTTP(ctx, addr, mux, log)
}
EOF

sed -i "s/__NAME__/$NAME/g" \
  "$SVC_DIR/internal/adapters/httpapi/router.go"

echo "scaffolded services/$NAME (default port $PORT)"
