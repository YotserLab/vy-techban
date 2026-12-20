// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/products-service/internal/domain"
)

// Store persists product contracts in the products database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateContract(ctx context.Context, c *domain.Contract) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO product_contracts (id, provider_id, kind, person_id, external_ref, status, premium_cents, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		c.ID, c.ProviderID, c.Kind, nullIfEmpty(c.PersonID), nullIfEmpty(c.ExternalRef),
		c.Status, c.PremiumCents, c.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "products.contract.created", map[string]any{
		"providerId": c.ProviderID, "contractId": c.ID, "kind": c.Kind,
		"personId": c.PersonID, "status": c.Status,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListContracts(ctx context.Context, providerID, kind string) ([]domain.Contract, error) {
	query := `SELECT id, provider_id, kind, person_id, external_ref, status, premium_cents, created_at
		 FROM product_contracts WHERE provider_id = $1`
	args := []any{providerID}
	if kind != "" {
		query += ` AND kind = $2`
		args = append(args, kind)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Contract
	for rows.Next() {
		var c domain.Contract
		var personID, ref sql.NullString
		if err := rows.Scan(&c.ID, &c.ProviderID, &c.Kind, &personID, &ref,
			&c.Status, &c.PremiumCents, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.PersonID, c.ExternalRef = personID.String, ref.String
		out = append(out, c)
	}
	return out, rows.Err()
}

// PRD-R07: CancelContract transitions quoted|active → cancelled atomically.
func (s *Store) CancelContract(ctx context.Context, providerID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE product_contracts SET status = 'cancelled'
		 WHERE id = $1 AND provider_id = $2 AND status IN ('quoted','active')`, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var cur string
		if err := tx.QueryRowContext(ctx,
			`SELECT status FROM product_contracts WHERE id = $1 AND provider_id = $2`, id, providerID).Scan(&cur); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return domain.ErrInvalidTransition
	}
	if err := platform.InsertOutbox(ctx, tx, "products.contract.cancelled", map[string]any{
		"providerId": providerID, "contractId": id,
	}); err != nil {
		return err
	}
	return tx.Commit()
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
