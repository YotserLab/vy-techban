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
	"github.com/yotserlab/vy-techban-ms/services/commercial-service/internal/domain"
)

// Store persists commercial entities in the commercial database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateRepresentative(ctx context.Context, r *domain.Representative) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO representatives (id, provider_id, partner_id, user_id, name, code, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		r.ID, r.ProviderID, nullIfEmpty(r.PartnerID), nullIfEmpty(r.UserID),
		r.Name, r.Code, r.Status, r.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			// COM-R02
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.representative.created", map[string]any{
		"providerId": r.ProviderID, "partnerId": r.PartnerID,
		"representativeId": r.ID, "code": r.Code, "name": r.Name,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListRepresentatives(ctx context.Context, providerID string) ([]domain.Representative, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, partner_id, user_id, name, code, status, created_at
		 FROM representatives WHERE provider_id = $1 ORDER BY name`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Representative
	for rows.Next() {
		var r domain.Representative
		var partnerID, userID sql.NullString
		if err := rows.Scan(&r.ID, &r.ProviderID, &partnerID, &userID, &r.Name, &r.Code, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.PartnerID, r.UserID = partnerID.String, userID.String
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateProposal(ctx context.Context, p *domain.Proposal) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO proposals (id, provider_id, partner_id, person_id, title, amount_cents, status, created_by, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		p.ID, p.ProviderID, nullIfEmpty(p.PartnerID), nullIfEmpty(p.PersonID),
		p.Title, p.AmountCents, p.Status, nullIfEmpty(p.CreatedBy), p.CreatedAt, p.UpdatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.proposal.created", map[string]any{
		"providerId": p.ProviderID, "partnerId": p.PartnerID, "proposalId": p.ID,
		"title": p.Title, "amountCents": p.AmountCents, "createdBy": p.CreatedBy,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListProposals(ctx context.Context, providerID, status string) ([]domain.Proposal, error) {
	query := `SELECT id, provider_id, partner_id, person_id, title, amount_cents, status, reason,
		 created_by, decided_by, decided_at, created_at, updated_at
		 FROM proposals WHERE provider_id = $1`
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
	var out []domain.Proposal
	for rows.Next() {
		var p domain.Proposal
		var partnerID, personID, reason, createdBy, decidedBy, decidedAt sql.NullString
		if err := rows.Scan(&p.ID, &p.ProviderID, &partnerID, &personID, &p.Title, &p.AmountCents,
			&p.Status, &reason, &createdBy, &decidedBy, &decidedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.PartnerID, p.PersonID, p.Reason = partnerID.String, personID.String, reason.String
		p.CreatedBy, p.DecidedBy, p.DecidedAt = createdBy.String, decidedBy.String, decidedAt.String
		out = append(out, p)
	}
	return out, rows.Err()
}

// COM-R05: DecideProposal is a single conditional UPDATE so two concurrent
// decisions cannot both win; a follow-up read classifies the failure.
func (s *Store) DecideProposal(ctx context.Context, providerID, id, status string, allowedFrom []string, actorID, reason, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE proposals SET status = $1, decided_by = $2, decided_at = $3,
		 reason = COALESCE($4, reason), updated_at = $3
		 WHERE id = $5 AND provider_id = $6 AND status = ANY($7)`,
		status, actorID, at, nullIfEmpty(reason), id, providerID, allowedFrom)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var cur string
		qerr := tx.QueryRowContext(ctx,
			`SELECT status FROM proposals WHERE id = $1 AND provider_id = $2`, id, providerID).Scan(&cur)
		if errors.Is(qerr, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if qerr != nil {
			return qerr
		}
		return domain.ErrInvalidTransition
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.proposal.decided", map[string]any{
		"providerId": providerID, "proposalId": id, "status": status,
		"decidedBy": actorID, "reason": reason,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreateTariff(ctx context.Context, t *domain.Tariff) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO tariffs (id, provider_id, partner_id, name, level, percent_bps, fixed_cents, version, active, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		t.ID, t.ProviderID, nullIfEmpty(t.PartnerID), t.Name, t.Level,
		t.PercentBps, t.FixedCents, t.Version, t.Active, t.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			// COM-R07
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.tariff.created", map[string]any{
		"providerId": t.ProviderID, "partnerId": t.PartnerID, "tariffId": t.ID,
		"name": t.Name, "level": t.Level, "version": t.Version,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListTariffs(ctx context.Context, providerID string) ([]domain.Tariff, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, partner_id, name, level, percent_bps, fixed_cents, version, active, created_at
		 FROM tariffs WHERE provider_id = $1 ORDER BY name, level, version`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Tariff
	for rows.Next() {
		var t domain.Tariff
		var partnerID sql.NullString
		if err := rows.Scan(&t.ID, &t.ProviderID, &partnerID, &t.Name, &t.Level,
			&t.PercentBps, &t.FixedCents, &t.Version, &t.Active, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.PartnerID = partnerID.String
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateLead(ctx context.Context, l *domain.Lead) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO crm_leads (id, provider_id, partner_id, name, region, stage, owner_id, notes, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		l.ID, l.ProviderID, nullIfEmpty(l.PartnerID), l.Name, nullIfEmpty(l.Region),
		l.Stage, nullIfEmpty(l.OwnerID), nullIfEmpty(l.Notes), l.CreatedAt, l.UpdatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.lead.created", map[string]any{
		"providerId": l.ProviderID, "partnerId": l.PartnerID, "leadId": l.ID,
		"name": l.Name, "region": l.Region,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListLeads(ctx context.Context, providerID, stage string) ([]domain.Lead, error) {
	query := `SELECT id, provider_id, partner_id, name, region, stage, owner_id, notes, created_at, updated_at
		 FROM crm_leads WHERE provider_id = $1`
	args := []any{providerID}
	if stage != "" {
		query += ` AND stage = $2`
		args = append(args, stage)
	}
	query += " ORDER BY updated_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Lead
	for rows.Next() {
		var l domain.Lead
		var partnerID, region, ownerID, notes sql.NullString
		if err := rows.Scan(&l.ID, &l.ProviderID, &partnerID, &l.Name, &region,
			&l.Stage, &ownerID, &notes, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		l.PartnerID, l.Region, l.OwnerID, l.Notes = partnerID.String, region.String, ownerID.String, notes.String
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) SetLeadStage(ctx context.Context, providerID, id, stage, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE crm_leads SET stage = $1, updated_at = $2 WHERE id = $3 AND provider_id = $4`,
		stage, at, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	if err := platform.InsertOutbox(ctx, tx, "commercial.lead.stage_changed", map[string]any{
		"providerId": providerID, "leadId": id, "stage": stage,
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
