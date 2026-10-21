// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/benefits-service/internal/domain"
)

// Store persists benefits state in the benefits database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// PointsAccount returns (accountID, balance), auto-provisioning the
// account on first read (monolith semantics).
func (s *Store) PointsAccount(ctx context.Context, providerID, personID, id, at string) (string, int64, error) {
	var accID string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM points_accounts WHERE provider_id = $1 AND person_id = $2`,
		providerID, personID).Scan(&accID)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO points_accounts (id, provider_id, person_id, created_at) VALUES ($1,$2,$3,$4)
			 ON CONFLICT (provider_id, person_id) DO NOTHING`, id, providerID, personID, at); err != nil {
			return "", 0, err
		}
		if err := s.db.QueryRowContext(ctx,
			`SELECT id FROM points_accounts WHERE provider_id = $1 AND person_id = $2`,
			providerID, personID).Scan(&accID); err != nil {
			return "", 0, err
		}
		return accID, 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	var bal int64
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction = 'earn' THEN points ELSE -points END),0)
		 FROM points_entries WHERE account_id = $1`, accID).Scan(&bal)
	return accID, bal, err
}

// PostPointsEntry validates tenant ownership and balance (non-earn)
// inside the transaction, then appends the entry + outbox event.
func (s *Store) PostPointsEntry(ctx context.Context, providerID string, e *domain.PointsEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner string
	if err := tx.QueryRowContext(ctx,
		`SELECT provider_id FROM points_accounts WHERE id = $1`, e.AccountID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return err
	}
	if owner != providerID {
		return domain.ErrNotFound
	}
	if e.Direction != "earn" {
		var bal int64
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(CASE WHEN direction = 'earn' THEN points ELSE -points END),0)
			 FROM points_entries WHERE account_id = $1`, e.AccountID).Scan(&bal); err != nil {
			return err
		}
		if bal < e.Points {
			return domain.ErrInsufficientBalance
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO points_entries (id, provider_id, account_id, direction, points, reason, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.ID, providerID, e.AccountID, e.Direction, e.Points, nullIfEmpty(e.Reason), e.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "benefits.points.posted", map[string]any{
		"providerId": providerID, "accountId": e.AccountID,
		"direction": e.Direction, "points": e.Points,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreatePlan(ctx context.Context, providerID string, p *domain.Plan) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO plans (id, provider_id, name, description, monthly_cents, active, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		p.ID, providerID, p.Name, nullIfEmpty(p.Description), p.MonthlyCents, p.Active, nowRFC3339()); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "benefits.plan.created", map[string]any{
		"providerId": providerID, "planId": p.ID, "name": p.Name, "monthlyCents": p.MonthlyCents,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListPlans(ctx context.Context, providerID string) ([]domain.Plan, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, monthly_cents, active FROM plans WHERE provider_id = $1 ORDER BY name`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Plan
	for rows.Next() {
		var p domain.Plan
		var desc sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &desc, &p.MonthlyCents, &p.Active); err != nil {
			return nil, err
		}
		p.Description = desc.String
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpsertOffer inserts or updates by (provider, partner_name, title).
// NOTE: the returned ID on update is the caller-generated one; listings
// read the real stored ID.
func (s *Store) UpsertOffer(ctx context.Context, providerID string, o *domain.Offer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO marketplace_offers (id, provider_id, partner_name, title, category, points_cost, price_cents, available, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT (provider_id, partner_name, title) DO UPDATE
		 SET category = excluded.category, points_cost = excluded.points_cost,
		     price_cents = excluded.price_cents, available = excluded.available`,
		o.ID, providerID, o.PartnerName, o.Title, o.Category,
		o.PointsCost, o.PriceCents, o.Available, nowRFC3339()); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "benefits.offer.upserted", map[string]any{
		"providerId": providerID, "partnerName": o.PartnerName, "title": o.Title,
		"category": o.Category, "available": o.Available,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListOffers(ctx context.Context, providerID string) ([]domain.Offer, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, partner_name, title, category, points_cost, price_cents, available
		 FROM marketplace_offers WHERE provider_id = $1 ORDER BY category, title`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Offer
	for rows.Next() {
		var o domain.Offer
		if err := rows.Scan(&o.ID, &o.PartnerName, &o.Title, &o.Category,
			&o.PointsCost, &o.PriceCents, &o.Available); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) OfferExists(ctx context.Context, providerID, offerID string) (bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM marketplace_offers WHERE id = $1 AND provider_id = $2`, offerID, providerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) CreateConsent(ctx context.Context, providerID string, c *domain.OfferConsent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO offer_consents (id, provider_id, offer_id, person_id, source, granted, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, providerID, c.OfferID, c.PersonID, c.Source, c.Granted, c.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "benefits.consent.recorded", map[string]any{
		"providerId": providerID, "consentId": c.ID, "offerId": c.OfferID,
		"personId": c.PersonID, "source": c.Source, "granted": c.Granted,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListConsents(ctx context.Context, providerID, offerID string) ([]domain.OfferConsent, error) {
	query := `SELECT id, offer_id, person_id, source, granted, created_at
		 FROM offer_consents WHERE provider_id = $1`
	args := []any{providerID}
	if offerID != "" {
		query += ` AND offer_id = $2`
		args = append(args, offerID)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.OfferConsent
	for rows.Next() {
		var c domain.OfferConsent
		if err := rows.Scan(&c.ID, &c.OfferID, &c.PersonID,
			&c.Source, &c.Granted, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// isUniqueViolation detects Postgres SQLSTATE 23505 without importing pgx
// error types (database/sql is the chosen surface).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}
