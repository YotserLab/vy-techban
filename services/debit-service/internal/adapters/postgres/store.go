// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/debit-service/internal/domain"
)

// Store persists recurring debits in the debit database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateRecurringDebit(ctx context.Context, providerID string, d *domain.RecurringDebit) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO recurring_debits (id, provider_id, person_id, plan_id, amount_cents, day_of_month, status, next_run, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		d.ID, providerID, d.PersonID, nullIfEmpty(d.PlanID), d.AmountCents,
		d.DayOfMonth, d.Status, nullIfEmpty(d.NextRun), d.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "debit.recurring.created", map[string]any{
		"providerId": providerID, "debitId": d.ID, "personId": d.PersonID,
		"amountCents": d.AmountCents, "dayOfMonth": d.DayOfMonth,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListRecurringDebits(ctx context.Context, providerID, personID string) ([]domain.RecurringDebit, error) {
	query := `SELECT id, person_id, plan_id, amount_cents, day_of_month, status, next_run, created_at
		 FROM recurring_debits WHERE provider_id = $1`
	args := []any{providerID}
	if personID != "" {
		query += ` AND person_id = $2`
		args = append(args, personID)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RecurringDebit
	for rows.Next() {
		var d domain.RecurringDebit
		var planID, nextRun sql.NullString
		if err := rows.Scan(&d.ID, &d.PersonID, &planID, &d.AmountCents,
			&d.DayOfMonth, &d.Status, &nextRun, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.PlanID, d.NextRun = planID.String, nextRun.String
		out = append(out, d)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// isUniqueViolation detects Postgres SQLSTATE 23505 without importing pgx
// error types (database/sql is the chosen surface).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}
