package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// OutboxDDL creates the per-service outbox table. Include it in each
// service's 0001 migration.
const OutboxDDL = `CREATE TABLE IF NOT EXISTS outbox_events (
    id TEXT PRIMARY KEY,
    subject TEXT NOT NULL,
    payload TEXT NOT NULL,
    published_at TEXT,
    created_at TEXT NOT NULL
)`

// InsertOutbox records a domain event in the same transaction as the
// mutation that produced it (ADR-003 / outbox pattern).
func InsertOutbox(ctx context.Context, tx *sql.Tx, subject string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO outbox_events (id, subject, payload, created_at) VALUES ($1, $2, $3, $4)`,
		NewID(), subject, string(b), time.Now().UTC().Format(time.RFC3339))
	return err
}

// OutboxRelay publishes pending outbox rows to JetStream. Run it as a
// goroutine per service instance; SKIP LOCKED makes multi-replica safe.
type OutboxRelay struct {
	DB       *sql.DB
	JS       jetstream.JetStream
	Log      *slog.Logger
	Interval time.Duration
}

func (r *OutboxRelay) Run(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.drainOnce(ctx); err != nil && r.Log != nil {
				r.Log.Warn("outbox relay", "err", err)
			}
		}
	}
}

func (r *OutboxRelay) drainOnce(ctx context.Context) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		`SELECT id, subject, payload FROM outbox_events
		 WHERE published_at IS NULL ORDER BY created_at LIMIT 100
		 FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return err
	}
	type pending struct{ id, subject, payload string }
	var batch []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.subject, &p.payload); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range batch {
		if _, err := r.JS.Publish(ctx, p.subject, []byte(p.payload)); err != nil {
			return err // leave unpublished; retried next tick
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE outbox_events SET published_at = $1 WHERE id = $2`, now, p.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
