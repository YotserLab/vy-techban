// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/provider-service/internal/domain"
)

// Store persists tenancy entities in the provider database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateProvider(ctx context.Context, p *domain.Provider) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO providers (id, slug, name, status, created_at) VALUES ($1,$2,$3,$4,$5)`,
		p.ID, p.Slug, p.Name, p.Status, p.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "provider.provider.created", map[string]any{
		"providerId": p.ID, "slug": p.Slug, "name": p.Name,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetProviderBySlug(ctx context.Context, slug string) (*domain.Provider, error) {
	var p domain.Provider
	err := s.db.QueryRowContext(ctx,
		`SELECT id, slug, name, status, created_at FROM providers WHERE slug = $1`, slug).
		Scan(&p.ID, &p.Slug, &p.Name, &p.Status, &p.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	return &p, err
}

func (s *Store) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, slug, name, status, created_at FROM providers ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Provider
	for rows.Next() {
		var p domain.Provider
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreatePartner(ctx context.Context, p *domain.Partner) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO partners (id, provider_id, slug, name, status, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		p.ID, p.ProviderID, p.Slug, p.Name, p.Status, p.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "provider.partner.created", map[string]any{
		"providerId": p.ProviderID, "partnerId": p.ID, "slug": p.Slug, "name": p.Name,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListPartners(ctx context.Context, providerID string) ([]domain.Partner, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, slug, name, status, created_at
		 FROM partners WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Partner
	for rows.Next() {
		var p domain.Partner
		if err := rows.Scan(&p.ID, &p.ProviderID, &p.Slug, &p.Name, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SetPartnerStatus(ctx context.Context, providerID, id, status string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE partners SET status = $1 WHERE provider_id = $2 AND id = $3`, status, providerID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	if err := platform.InsertOutbox(ctx, tx, "provider.partner.status_changed", map[string]any{
		"providerId": providerID, "partnerId": id, "status": status,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// isUniqueViolation detects Postgres SQLSTATE 23505 without importing pgx
// error types (database/sql is the chosen surface).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}
