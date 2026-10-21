// Package postgres implements the domain.Store driven port.
// Audit rows are append-only by design — no UPDATE/DELETE exists here.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/domain"
)

// Store persists the immutable audit trail in the audit database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) Record(ctx context.Context, e *domain.AuditEvent) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_events (id, provider_id, stream, seq, subject, payload, received_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.ID, nullIfEmpty(e.ProviderID), e.Stream, e.Seq, e.Subject, e.Payload, e.ReceivedAt)
	if isUniqueViolation(err) {
		return domain.ErrConflict
	}
	return err
}

func (s *Store) List(ctx context.Context, providerID, subject string) ([]domain.AuditEvent, error) {
	query := `SELECT id, provider_id, stream, seq, subject, payload, received_at
		 FROM audit_events WHERE ($1 = '' OR provider_id = $1)`
	args := []any{providerID}
	if subject != "" {
		query += ` AND subject = $2`
		args = append(args, subject)
	}
	query += " ORDER BY received_at DESC LIMIT 500"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditEvent
	for rows.Next() {
		var e domain.AuditEvent
		var pid sql.NullString
		if err := rows.Scan(&e.ID, &pid, &e.Stream, &e.Seq,
			&e.Subject, &e.Payload, &e.ReceivedAt); err != nil {
			return nil, err
		}
		e.ProviderID = pid.String
		out = append(out, e)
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
