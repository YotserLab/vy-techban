package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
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
	DB        *sql.DB
	JS        jetstream.JetStream
	Log       *slog.Logger
	Interval  time.Duration
	BatchSize int
}

// EDG-R11: relay throughput is configurable and sized above peak ingestion.
// resolveConfig resolves batch size and tick interval. Explicit struct
// fields win; then env vars OUTBOX_BATCH_SIZE / OUTBOX_RELAY_INTERVAL;
// then throughput-oriented defaults (1000 rows / 250ms = up to ~4k
// events/s ceiling, versus the original hardcoded ~50/s — the drain
// bottleneck measured under load in 2026-12 chaos experiments).
func (r *OutboxRelay) resolveConfig() (int, time.Duration) {
	batch := r.BatchSize
	if batch <= 0 {
		batch = 1000
		if v, err := strconv.Atoi(os.Getenv("OUTBOX_BATCH_SIZE")); err == nil && v > 0 {
			batch = v
		}
	}
	interval := r.Interval
	if interval <= 0 {
		interval = 250 * time.Millisecond
		if d, err := time.ParseDuration(os.Getenv("OUTBOX_RELAY_INTERVAL")); err == nil && d > 0 {
			interval = d
		}
	}
	return batch, interval
}

func (r *OutboxRelay) Run(ctx context.Context) {
	batch, interval := r.resolveConfig()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.drainBatch(ctx, batch); err != nil && r.Log != nil {
				r.Log.Warn("outbox relay", "err", err)
			}
		}
	}
}

func (r *OutboxRelay) drainBatch(ctx context.Context, batchSize int) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx,
		fmt.Sprintf(`SELECT id, subject, payload FROM outbox_events
		 WHERE published_at IS NULL ORDER BY created_at LIMIT %d
		 FOR UPDATE SKIP LOCKED`, batchSize))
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
	ids := make([]string, 0, len(batch))
	for _, p := range batch {
		if _, err := r.JS.Publish(ctx, p.subject, []byte(p.payload)); err != nil {
			return err // leave unpublished; retried next tick
		}
		ids = append(ids, p.id)
	}
	if len(ids) == 0 {
		return tx.Commit()
	}
	// single batch UPDATE instead of per-row writes: at high drain rates
	// the per-statement round trip dominated the tick.
	_, err = tx.ExecContext(ctx,
		`UPDATE outbox_events SET published_at = $1 WHERE id = ANY($2)`, now, ids)
	if err != nil {
		return err
	}
	return tx.Commit()
}
