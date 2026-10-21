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
	"github.com/yotserlab/vy-techban-ms/services/link-service/internal/domain"
)

// Store persists payment links and charge bindings in the link database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

const linkCols = `id, provider_id, partner_id, kind, amount_cents, currency,
	description, token, active, max_uses, uses, expires_at, created_at`

func (s *Store) CreateLink(ctx context.Context, l *domain.PaymentLink) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO payment_links (`+linkCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		l.ID, l.ProviderID, nullIfEmpty(l.PartnerID), l.Kind, l.AmountCents,
		l.Currency, nullIfEmpty(l.Description), l.Token, l.Active,
		l.MaxUses, l.Uses, nullIfEmpty(l.ExpiresAt), l.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "link.link.created", map[string]any{
		"providerId": l.ProviderID, "partnerId": l.PartnerID, "linkId": l.ID,
		"kind": l.Kind, "amountCents": l.AmountCents, "currency": l.Currency,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListLinks(ctx context.Context, providerID string) ([]domain.PaymentLink, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+linkCols+` FROM payment_links WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PaymentLink
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// ResolveLink loads a link by token enforcing the usage guards:
// unknown or expired → ErrNotFound (expired looks absent); revoked or
// exhausted → ErrInvalidInput. Expiry is compared in SQL — RFC3339
// sorts lexicographically.
func (s *Store) ResolveLink(ctx context.Context, token, now string) (*domain.PaymentLink, error) {
	l, err := scanLink(s.db.QueryRowContext(ctx,
		`SELECT `+linkCols+` FROM payment_links WHERE token = $1
		 AND (expires_at IS NULL OR expires_at > $2)`, token, now))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !l.Active || (l.MaxUses != nil && l.Uses >= *l.MaxUses) {
		return nil, domain.ErrInvalidInput
	}
	return l, nil
}

func (s *Store) RevokeLink(ctx context.Context, providerID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE payment_links SET active = FALSE WHERE id = $1 AND provider_id = $2`, id, providerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	if err := platform.InsertOutbox(ctx, tx, "link.link.revoked", map[string]any{
		"providerId": providerID, "linkId": id,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ConsumeUse increments uses iff the link still has capacity and inserts
// the charge binding + outbox event in one transaction.
func (s *Store) ConsumeUse(ctx context.Context, providerID, linkID, paymentID, chargeID, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE payment_links SET uses = uses + 1
		 WHERE id = $1 AND active AND (max_uses IS NULL OR uses < max_uses)`, linkID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO payment_link_charges (id, provider_id, link_id, payment_id, created_at)
		 VALUES ($1,$2,$3,$4,$5)`, chargeID, providerID, linkID, paymentID, at); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "link.charge.recorded", map[string]any{
		"providerId": providerID, "linkId": linkID, "paymentId": paymentID,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ChargeExists(ctx context.Context, linkID, paymentID string) (bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM payment_link_charges WHERE link_id = $1 AND payment_id = $2`,
		linkID, paymentID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ListChargePaymentIDs(ctx context.Context, providerID, linkID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT payment_id FROM payment_link_charges WHERE provider_id = $1 AND link_id = $2 ORDER BY created_at`,
		providerID, linkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLink(r rowScanner) (*domain.PaymentLink, error) {
	var l domain.PaymentLink
	var partnerID, desc, exp sql.NullString
	var maxUses sql.NullInt64
	err := r.Scan(&l.ID, &l.ProviderID, &partnerID, &l.Kind, &l.AmountCents,
		&l.Currency, &desc, &l.Token, &l.Active, &maxUses, &l.Uses, &exp, &l.CreatedAt)
	l.PartnerID, l.Description, l.ExpiresAt = partnerID.String, desc.String, exp.String
	if maxUses.Valid {
		l.MaxUses = &maxUses.Int64
	}
	return &l, err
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
