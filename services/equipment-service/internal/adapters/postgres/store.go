// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/equipment-service/internal/domain"
)

// Store persists equipment entities in the equipment database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateAsset(ctx context.Context, a *domain.Asset) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO assets (id, provider_id, partner_id, kind, serial, model, status, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		a.ID, a.ProviderID, nullIfEmpty(a.PartnerID), a.Kind, a.Serial,
		nullIfEmpty(a.Model), a.Status, a.CreatedAt, a.UpdatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "equipment.asset.created", map[string]any{
		"providerId": a.ProviderID, "partnerId": a.PartnerID,
		"assetId": a.ID, "kind": a.Kind, "serial": a.Serial,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListAssets(ctx context.Context, providerID, status string) ([]domain.Asset, error) {
	query := `SELECT id, provider_id, partner_id, kind, serial, model, status, assigned_to, created_at, updated_at
		 FROM assets WHERE provider_id = $1`
	args := []any{providerID}
	if status != "" {
		query += ` AND status = $2`
		args = append(args, status)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Asset
	for rows.Next() {
		var a domain.Asset
		var partnerID, model, assignedTo sql.NullString
		if err := rows.Scan(&a.ID, &a.ProviderID, &partnerID, &a.Kind, &a.Serial,
			&model, &a.Status, &assignedTo, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.PartnerID, a.Model, a.AssignedTo = partnerID.String, model.String, assignedTo.String
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) SetAssetStatus(ctx context.Context, providerID, id, status, assignedTo, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE assets SET status = $1, assigned_to = COALESCE($2, assigned_to), updated_at = $3
		 WHERE id = $4 AND provider_id = $5`,
		status, nullIfEmpty(assignedTo), at, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	if err := platform.InsertOutbox(ctx, tx, "equipment.asset.status_changed", map[string]any{
		"providerId": providerID, "assetId": id, "status": status, "assignedTo": assignedTo,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreateTerminal(ctx context.Context, t *domain.Terminal) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO terminals (id, provider_id, partner_id, asset_id, label, capabilities, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		t.ID, t.ProviderID, nullIfEmpty(t.PartnerID), nullIfEmpty(t.AssetID),
		t.Label, t.Capabilities, t.Status, t.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "equipment.terminal.created", map[string]any{
		"providerId": t.ProviderID, "partnerId": t.PartnerID,
		"terminalId": t.ID, "label": t.Label, "capabilities": t.Capabilities,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListTerminals(ctx context.Context, providerID string) ([]domain.Terminal, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, partner_id, asset_id, label, capabilities, status, created_at
		 FROM terminals WHERE provider_id = $1 ORDER BY label`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Terminal
	for rows.Next() {
		var t domain.Terminal
		var partnerID, assetID sql.NullString
		if err := rows.Scan(&t.ID, &t.ProviderID, &partnerID, &assetID,
			&t.Label, &t.Capabilities, &t.Status, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.PartnerID, t.AssetID = partnerID.String, assetID.String
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTerminal(ctx context.Context, providerID, id string) (*domain.Terminal, error) {
	var t domain.Terminal
	var partnerID, assetID sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, provider_id, partner_id, asset_id, label, capabilities, status, created_at
		 FROM terminals WHERE id = $1 AND provider_id = $2`, id, providerID).
		Scan(&t.ID, &t.ProviderID, &partnerID, &assetID, &t.Label, &t.Capabilities, &t.Status, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	t.PartnerID, t.AssetID = partnerID.String, assetID.String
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
