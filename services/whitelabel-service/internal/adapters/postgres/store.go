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
	"github.com/yotserlab/vy-techban-ms/services/whitelabel-service/internal/domain"
)

// Store persists whitelabel entities in the whitelabel database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// CurrentVersion returns the setting id/version for (owner,key);
// id == "" means no row exists yet.
func (s *Store) CurrentVersion(ctx context.Context, ownerKind, ownerID, key string) (string, int, error) {
	var id string
	var ver int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, version FROM settings WHERE owner_kind = $1 AND owner_id = $2 AND key = $3`,
		ownerKind, ownerID, key).Scan(&id, &ver)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return id, ver, err
}

// UpsertSetting writes the versioned setting and appends the history
// row + outbox event atomically.
func (s *Store) UpsertSetting(ctx context.Context, st *domain.Setting) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if st.Version == 1 {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO settings (id, owner_kind, owner_id, key, value, version, updated_by, created_at, updated_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			st.ID, st.OwnerKind, st.OwnerID, st.Key, st.Value, st.Version,
			nullIfEmpty(st.UpdatedBy), st.UpdatedAt, st.UpdatedAt); err != nil {
			if isUniqueViolation(err) {
				return domain.ErrConflict
			}
			return err
		}
	} else {
		res, err := tx.ExecContext(ctx,
			`UPDATE settings SET value = $1, version = $2, updated_by = $3, updated_at = $4
			 WHERE id = $5 AND version = $6`,
			st.Value, st.Version, nullIfEmpty(st.UpdatedBy), st.UpdatedAt, st.ID, st.Version-1)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return domain.ErrConflict // concurrent writer bumped the version first
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO setting_history (id, setting_id, owner_kind, owner_id, key, value, version, changed_by, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		platform.NewID(), st.ID, st.OwnerKind, st.OwnerID, st.Key, st.Value,
		st.Version, nullIfEmpty(st.UpdatedBy), st.UpdatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "whitelabel.setting.changed", map[string]any{
		"providerId": st.OwnerID, "ownerKind": st.OwnerKind, "key": st.Key,
		"version": st.Version, "updatedBy": st.UpdatedBy,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListSettings(ctx context.Context, ownerKind, ownerID string) ([]domain.Setting, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, owner_kind, owner_id, key, value, version, updated_by, updated_at
		 FROM settings WHERE owner_kind = $1 AND owner_id = $2 ORDER BY key`, ownerKind, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSettings(rows)
}

func (s *Store) SettingHistory(ctx context.Context, ownerKind, ownerID, key string) ([]domain.Setting, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT setting_id, owner_kind, owner_id, key, value, version, changed_by, created_at
		 FROM setting_history WHERE owner_kind = $1 AND owner_id = $2 AND key = $3
		 ORDER BY version DESC`, ownerKind, ownerID, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSettings(rows)
}

func scanSettings(rows *sql.Rows) ([]domain.Setting, error) {
	var out []domain.Setting
	for rows.Next() {
		var st domain.Setting
		var ub sql.NullString
		if err := rows.Scan(&st.ID, &st.OwnerKind, &st.OwnerID, &st.Key,
			&st.Value, &st.Version, &ub, &st.UpdatedAt); err != nil {
			return nil, err
		}
		st.UpdatedBy = ub.String
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) CreateRef(ctx context.Context, providerID string, r *domain.Ref) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO provider_refs (id, provider_id, kind, code, name, meta, active, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		r.ID, providerID, r.Kind, r.Code, r.Name, r.Meta, r.Active, r.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "whitelabel.ref.created", map[string]any{
		"providerId": providerID, "refId": r.ID, "kind": r.Kind, "code": r.Code, "name": r.Name,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListRefs(ctx context.Context, providerID, kind string) ([]domain.Ref, error) {
	query := `SELECT id, kind, code, name, meta, active, created_at
		 FROM provider_refs WHERE provider_id = $1`
	args := []any{providerID}
	if kind != "" {
		query += ` AND kind = $2`
		args = append(args, kind)
	}
	query += " ORDER BY kind, code"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Ref
	for rows.Next() {
		var r domain.Ref
		if err := rows.Scan(&r.ID, &r.Kind, &r.Code, &r.Name, &r.Meta, &r.Active, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRef(ctx context.Context, providerID, id string, name *string, active *bool) (*domain.Ref, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE provider_refs SET name = COALESCE($1, name), active = COALESCE($2, active)
		 WHERE id = $3 AND provider_id = $4`, name, active, id, providerID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, domain.ErrNotFound
	}
	var r domain.Ref
	err = s.db.QueryRowContext(ctx,
		`SELECT id, kind, code, name, meta, active, created_at
		 FROM provider_refs WHERE id = $1 AND provider_id = $2`, id, providerID).
		Scan(&r.ID, &r.Kind, &r.Code, &r.Name, &r.Meta, &r.Active, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return &r, err
}

func (s *Store) CreateWindow(ctx context.Context, w *domain.MaintenanceWindow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO maintenance_windows (id, provider_id, title, starts_at, ends_at, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		w.ID, w.ProviderID, w.Title, w.StartsAt, w.EndsAt, w.Status, w.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "whitelabel.maintenance.scheduled", map[string]any{
		"providerId": w.ProviderID, "windowId": w.ID, "title": w.Title,
		"startsAt": w.StartsAt, "endsAt": w.EndsAt,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListWindows(ctx context.Context, providerID string) ([]domain.MaintenanceWindow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, title, starts_at, ends_at, status, created_at
		 FROM maintenance_windows WHERE provider_id = $1 ORDER BY starts_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MaintenanceWindow
	for rows.Next() {
		var w domain.MaintenanceWindow
		if err := rows.Scan(&w.ID, &w.ProviderID, &w.Title, &w.StartsAt,
			&w.EndsAt, &w.Status, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) CloseWindow(ctx context.Context, providerID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE maintenance_windows SET status = 'closed'
		 WHERE id = $1 AND provider_id = $2 AND status IN ('scheduled','active')`, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var cur string
		qerr := tx.QueryRowContext(ctx,
			`SELECT status FROM maintenance_windows WHERE id = $1 AND provider_id = $2`, id, providerID).Scan(&cur)
		if errors.Is(qerr, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if qerr != nil {
			return qerr
		}
		return domain.ErrInvalidInput
	}
	if err := platform.InsertOutbox(ctx, tx, "whitelabel.maintenance.closed", map[string]any{
		"providerId": providerID, "windowId": id,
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
