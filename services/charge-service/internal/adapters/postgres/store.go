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
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/domain"
)

// Store persists payments/captures in the charge database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreatePayment(ctx context.Context, p *domain.Payment) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO payments (id, provider_id, partner_id, person_id, method, amount_cents, currency, status, sandbox, external_id, idempotency_key, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		p.ID, p.ProviderID, nullIfEmpty(p.PartnerID), nullIfEmpty(p.PersonID),
		p.Method, p.AmountCents, p.Currency, p.Status, p.Sandbox,
		nullIfEmpty(p.ExternalID), nullIfEmpty(p.IdempotencyKey), p.CreatedAt, p.UpdatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "charge.payment.created", map[string]any{
		"providerId": p.ProviderID, "partnerId": p.PartnerID, "paymentId": p.ID,
		"method": p.Method, "amountCents": p.AmountCents, "currency": p.Currency,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// FindByIdempotencyKey resolves a replayed operation: returns the
// existing payment plus its capture when present.
func (s *Store) FindByIdempotencyKey(ctx context.Context, providerID, key string) (*domain.Payment, *domain.Capture, error) {
	var p domain.Payment
	var c domain.Capture
	var partnerID, personID, externalID, idemKey sql.NullString
	var capID, terminalID, capPaymentID, capChannel, capCreatedAt sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT p.id, p.provider_id, p.partner_id, p.person_id, p.method, p.amount_cents,
		        p.currency, p.status, p.sandbox, p.external_id, p.idempotency_key,
		        p.created_at, p.updated_at,
		        c.id, c.terminal_id, c.payment_id, c.channel, c.created_at
		 FROM payments p LEFT JOIN captures c ON c.payment_id = p.id
		 WHERE p.provider_id = $1 AND (p.idempotency_key = $2 OR c.idempotency_key = $2)`,
		providerID, key).
		Scan(&p.ID, &p.ProviderID, &partnerID, &personID, &p.Method, &p.AmountCents,
			&p.Currency, &p.Status, &p.Sandbox, &externalID, &idemKey, &p.CreatedAt, &p.UpdatedAt,
			&capID, &terminalID, &capPaymentID, &capChannel, &capCreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	p.PartnerID, p.PersonID, p.ExternalID, p.IdempotencyKey =
		partnerID.String, personID.String, externalID.String, idemKey.String
	if !capID.Valid {
		return &p, nil, nil
	}
	c.ID, c.TerminalID, c.PaymentID, c.Channel, c.CreatedAt =
		capID.String, terminalID.String, capPaymentID.String, capChannel.String, capCreatedAt.String
	return &p, &c, nil
}

func (s *Store) GetPayment(ctx context.Context, providerID, id string) (*domain.Payment, error) {
	var p domain.Payment
	var partnerID, personID, externalID, idemKey sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, provider_id, partner_id, person_id, method, amount_cents, currency,
		        status, sandbox, external_id, idempotency_key, created_at, updated_at
		 FROM payments WHERE id = $1 AND provider_id = $2`, id, providerID).
		Scan(&p.ID, &p.ProviderID, &partnerID, &personID, &p.Method, &p.AmountCents,
			&p.Currency, &p.Status, &p.Sandbox, &externalID, &idemKey, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	p.PartnerID, p.PersonID, p.ExternalID, p.IdempotencyKey =
		partnerID.String, personID.String, externalID.String, idemKey.String
	return &p, err
}

func (s *Store) ListPayments(ctx context.Context, providerID, status string) ([]domain.Payment, error) {
	query := `SELECT id, provider_id, partner_id, person_id, method, amount_cents, currency,
		 status, sandbox, external_id, idempotency_key, created_at, updated_at
		 FROM payments WHERE provider_id = $1`
	args := []any{providerID}
	if status != "" {
		query += ` AND status = $2`
		args = append(args, status)
	}
	query += " ORDER BY created_at DESC, id DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Payment
	for rows.Next() {
		var p domain.Payment
		var partnerID, personID, externalID, idemKey sql.NullString
		if err := rows.Scan(&p.ID, &p.ProviderID, &partnerID, &personID, &p.Method,
			&p.AmountCents, &p.Currency, &p.Status, &p.Sandbox, &externalID, &idemKey,
			&p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.PartnerID, p.PersonID, p.ExternalID, p.IdempotencyKey =
			partnerID.String, personID.String, externalID.String, idemKey.String
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SetPaymentStatus(ctx context.Context, providerID, id, status string, allowedFrom []string, at string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE payments SET status = $1, updated_at = $2
		 WHERE id = $3 AND provider_id = $4 AND status = ANY($5)`,
		status, at, id, providerID, allowedFrom)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var current string
		qerr := tx.QueryRowContext(ctx,
			`SELECT status FROM payments WHERE id = $1 AND provider_id = $2`, id, providerID).Scan(&current)
		if errors.Is(qerr, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if qerr != nil {
			return qerr
		}
		return domain.ErrInvalidTransition
	}
	if err := platform.InsertOutbox(ctx, tx, "charge.payment.status_changed", map[string]any{
		"providerId": providerID, "paymentId": id, "status": status,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateCapturedPayment inserts payment, capture and their outbox events in
// one transaction, making capture atomic instead of a dual write.
func (s *Store) CreateCapturedPayment(ctx context.Context, providerID string, p *domain.Payment, c *domain.Capture, idemKey string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO payments (id, provider_id, partner_id, person_id, method, amount_cents, currency, status, sandbox, external_id, idempotency_key, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		p.ID, providerID, nullIfEmpty(p.PartnerID), nullIfEmpty(p.PersonID),
		p.Method, p.AmountCents, p.Currency, p.Status, p.Sandbox,
		nullIfEmpty(p.ExternalID), nullIfEmpty(p.IdempotencyKey), p.CreatedAt, p.UpdatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO captures (id, provider_id, terminal_id, payment_id, channel, idempotency_key, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, providerID, nullIfEmpty(c.TerminalID), c.PaymentID, c.Channel,
		nullIfEmpty(idemKey), c.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	// PAY-R04
	if err := platform.InsertOutbox(ctx, tx, "charge.payment.created", map[string]any{
		"providerId": providerID, "partnerId": p.PartnerID, "paymentId": p.ID,
		"method": p.Method, "amountCents": p.AmountCents, "currency": p.Currency, "status": p.Status,
	}); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "charge.capture.recorded", map[string]any{
		"providerId": providerID, "captureId": c.ID, "paymentId": c.PaymentID,
		"terminalId": c.TerminalID, "channel": c.Channel,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FindRefundByIdempotencyKey(ctx context.Context, providerID, key string) (*domain.Refund, error) {
	var r domain.Refund
	var processedAt sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, provider_id, payment_id, amount_cents, status, idempotency_key, created_at, processed_at
		 FROM refunds WHERE provider_id = $1 AND idempotency_key = $2`, providerID, key).
		Scan(&r.ID, &r.ProviderID, &r.PaymentID, &r.AmountCents, &r.Status,
			&r.IdempotencyKey, &r.CreatedAt, &processedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.ProcessedAt = processedAt.String
	return &r, nil
}

// CreateRefundAndMarkPayment persists the refund, moves the captured payment
// to refunded and records both facts in outbox events in one transaction.
func (s *Store) CreateRefundAndMarkPayment(ctx context.Context, refund *domain.Refund) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO refunds (id, provider_id, payment_id, amount_cents, status, idempotency_key, created_at, processed_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		refund.ID, refund.ProviderID, refund.PaymentID, refund.AmountCents,
		refund.Status, refund.IdempotencyKey, refund.CreatedAt, refund.ProcessedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE payments SET status = 'refunded', updated_at = $1
		 WHERE id = $2 AND provider_id = $3 AND status = 'captured'`,
		refund.ProcessedAt, refund.PaymentID, refund.ProviderID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrInvalidTransition
	}
	// PAY-R15b
	if err := platform.InsertOutbox(ctx, tx, "charge.refund.processed", map[string]any{
		"providerId": refund.ProviderID, "refundId": refund.ID, "paymentId": refund.PaymentID,
		"amountCents": refund.AmountCents,
	}); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "charge.payment.status_changed", map[string]any{
		"providerId": refund.ProviderID, "paymentId": refund.PaymentID, "status": "refunded",
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListCaptures(ctx context.Context, providerID, personID string) ([]domain.CaptureView, error) {
	query := `SELECT c.id, c.terminal_id, c.payment_id, p.person_id, p.method, p.amount_cents,
		 p.currency, c.channel, p.status, p.sandbox, c.created_at
		 FROM captures c JOIN payments p ON p.id = c.payment_id
		 WHERE c.provider_id = $1`
	args := []any{providerID}
	if personID != "" {
		query += ` AND p.person_id = $2`
		args = append(args, personID)
	}
	query += " ORDER BY c.created_at DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.CaptureView
	for rows.Next() {
		var v domain.CaptureView
		var terminalID, paymentID, person sql.NullString
		if err := rows.Scan(&v.ID, &terminalID, &paymentID, &person, &v.Method,
			&v.AmountCents, &v.Currency, &v.Channel, &v.Status, &v.Sandbox, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.TerminalID, v.PaymentID, v.PersonID = terminalID.String, paymentID.String, person.String
		out = append(out, v)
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
