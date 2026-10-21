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
	"github.com/yotserlab/vy-techban-ms/services/vault-service/internal/domain"
)

// Store persists card tokens in the vault database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

const tokenCols = `id, provider_id, partner_id, person_id, token, brand,
	last4, exp_month, exp_year, status, created_at`

func (s *Store) CreateToken(ctx context.Context, t *domain.CardToken) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO card_tokens (`+tokenCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		t.ID, t.ProviderID, nullIfEmpty(t.PartnerID), nullIfEmpty(t.PersonID),
		t.Token, t.Brand, t.Last4, t.ExpMonth, t.ExpYear, t.Status, t.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "vault.token.created", map[string]any{
		"providerId": t.ProviderID, "tokenId": t.ID, "brand": t.Brand, "last4": t.Last4,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListTokens(ctx context.Context, providerID string) ([]domain.CardToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+tokenCols+` FROM card_tokens WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.CardToken
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) ResolveToken(ctx context.Context, token string) (*domain.CardToken, error) {
	t, err := scanToken(s.db.QueryRowContext(ctx,
		`SELECT `+tokenCols+` FROM card_tokens WHERE token = $1`, token))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return t, err
}

func (s *Store) RevokeToken(ctx context.Context, providerID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE card_tokens SET status = 'revoked' WHERE id = $1 AND provider_id = $2`, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	if err := platform.InsertOutbox(ctx, tx, "vault.token.revoked", map[string]any{
		"providerId": providerID, "tokenId": id,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanToken(r rowScanner) (*domain.CardToken, error) {
	var t domain.CardToken
	var partnerID, personID sql.NullString
	err := r.Scan(&t.ID, &t.ProviderID, &partnerID, &personID, &t.Token,
		&t.Brand, &t.Last4, &t.ExpMonth, &t.ExpYear, &t.Status, &t.CreatedAt)
	t.PartnerID, t.PersonID = partnerID.String, personID.String
	return &t, err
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
