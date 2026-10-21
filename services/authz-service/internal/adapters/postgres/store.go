// Package postgres implements the domain.Store driven port.
package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/authz-service/internal/domain"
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

func (s *Store) CreateGrant(ctx context.Context, providerID, userID, accountID string) (*domain.Grant, error) {
	g := &domain.Grant{
		ID:         platform.NewID(),
		ProviderID: providerID,
		UserID:     userID,
		AccountID:  accountID,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO account_grants (id, provider_id, user_id, account_id, created_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (provider_id, user_id, account_id) DO NOTHING`,
		g.ID, g.ProviderID, g.UserID, g.AccountID, g.CreatedAt)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Store) ListGrants(ctx context.Context, providerID, userID string) ([]domain.Grant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, user_id, account_id, created_at
		 FROM account_grants WHERE provider_id = $1 AND ($2 = '' OR user_id = $2)
		 ORDER BY created_at DESC`, providerID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Grant
	for rows.Next() {
		var g domain.Grant
		if err := rows.Scan(&g.ID, &g.ProviderID, &g.UserID, &g.AccountID, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) RevokeGrant(ctx context.Context, providerID, id string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM account_grants WHERE provider_id = $1 AND id = $2`, providerID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) HasGrant(ctx context.Context, providerID, userID, accountID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM account_grants
		 WHERE provider_id = $1 AND user_id = $2 AND account_id = $3`,
		providerID, userID, accountID).Scan(&n)
	return n > 0, err
}
