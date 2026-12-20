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
	"github.com/yotserlab/vy-techban-ms/services/wallet-service/internal/domain"
)

// Store persists wallet entities in the wallet database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateAccount(ctx context.Context, a *domain.Account) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO wallet_accounts (id, provider_id, person_id, partner_id, kind, currency, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		a.ID, a.ProviderID, nullIfEmpty(a.PersonID), nullIfEmpty(a.PartnerID),
		a.Kind, a.Currency, a.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "wallet.account.created", map[string]any{
		"providerId": a.ProviderID, "accountId": a.ID, "kind": a.Kind, "currency": a.Currency,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListAccounts(ctx context.Context, providerID string) ([]domain.Account, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, person_id, partner_id, kind, currency, created_at
		 FROM wallet_accounts WHERE provider_id = $1 ORDER BY created_at`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Account
	for rows.Next() {
		var a domain.Account
		var personID, partnerID sql.NullString
		if err := rows.Scan(&a.ID, &a.ProviderID, &personID, &partnerID,
			&a.Kind, &a.Currency, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.PersonID, a.PartnerID = personID.String, partnerID.String
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountOwner returns the provider that owns the account.
func (s *Store) AccountOwner(ctx context.Context, accountID string) (string, error) {
	var owner string
	err := s.db.QueryRowContext(ctx,
		`SELECT provider_id FROM wallet_accounts WHERE id = $1`, accountID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	return owner, err
}

// Balance returns cents; credits positive, debits negative.
func (s *Store) Balance(ctx context.Context, accountID string) (int64, error) {
	var bal int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction = 'credit' THEN amount_cents ELSE -amount_cents END), 0)
		 FROM ledger_entries WHERE account_id = $1`, accountID).Scan(&bal)
	return bal, err
}

// WAL-R04, WAL-R05, WAL-R06: PostEntry appends an immutable posting. Ownership and sufficient
// balance are verified inside the same transaction. A posting that
// names a payment_id is idempotent: a replay returns the existing
// entry instead of double-posting (see 0003_wallet.sql).
func (s *Store) PostEntry(ctx context.Context, providerID string, e *domain.LedgerEntry) error {
	if e.PaymentID != "" {
		replayed, err := s.entryByPayment(ctx, providerID, e.PaymentID, e)
		if err != nil || replayed {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner string
	err = tx.QueryRowContext(ctx,
		`SELECT provider_id FROM wallet_accounts WHERE id = $1`, e.AccountID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	if owner != providerID {
		return domain.ErrNotFound
	}
	if e.Direction == "debit" {
		var bal int64
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(CASE WHEN direction = 'credit' THEN amount_cents ELSE -amount_cents END), 0)
			 FROM ledger_entries WHERE account_id = $1`, e.AccountID).Scan(&bal); err != nil {
			return err
		}
		if bal < e.AmountCents {
			return domain.ErrInsufficientBalance
		}
	}
	if _, err = tx.ExecContext(ctx,
		`INSERT INTO ledger_entries (id, provider_id, account_id, direction, amount_cents, reference, payment_id, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		e.ID, providerID, e.AccountID, e.Direction, e.AmountCents,
		nullIfEmpty(e.Reference), nullIfEmpty(e.PaymentID), e.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "wallet.entry.posted", map[string]any{
		"providerId": providerID, "accountId": e.AccountID, "entryId": e.ID,
		"direction": e.Direction, "amountCents": e.AmountCents, "reference": e.Reference,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// entryByPayment loads an existing posting anchored on payment_id into
// e, returning replayed=true when the payment was already posted.
func (s *Store) entryByPayment(ctx context.Context, providerID, paymentID string, e *domain.LedgerEntry) (bool, error) {
	var ref, pid sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, account_id, direction, amount_cents, reference, payment_id, created_at
		 FROM ledger_entries WHERE provider_id = $1 AND payment_id = $2`,
		providerID, paymentID).
		Scan(&e.ID, &e.AccountID, &e.Direction, &e.AmountCents, &ref, &pid, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	e.Reference, e.PaymentID = ref.String, pid.String
	return true, nil
}

func (s *Store) ListEntries(ctx context.Context, providerID, accountID string) ([]domain.LedgerEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, account_id, direction, amount_cents, reference, payment_id, created_at
		 FROM ledger_entries WHERE account_id = $1 AND provider_id = $2 ORDER BY created_at`,
		accountID, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.LedgerEntry
	for rows.Next() {
		var e domain.LedgerEntry
		var ref, pid sql.NullString
		if err := rows.Scan(&e.ID, &e.AccountID, &e.Direction, &e.AmountCents,
			&ref, &pid, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Reference, e.PaymentID = ref.String, pid.String
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateScheduledPayment(ctx context.Context, providerID string, sp *domain.ScheduledPayment, createdBy string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO scheduled_payments (id, provider_id, account_id, beneficiary, amount_cents, scheduled_for, status, created_by, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		sp.ID, providerID, sp.AccountID, sp.Beneficiary, sp.AmountCents,
		sp.ScheduledFor, sp.Status, nullIfEmpty(createdBy), sp.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "wallet.payment.scheduled", map[string]any{
		"providerId": providerID, "scheduledPaymentId": sp.ID, "accountId": sp.AccountID,
		"beneficiary": sp.Beneficiary, "amountCents": sp.AmountCents, "scheduledFor": sp.ScheduledFor,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListScheduledPayments(ctx context.Context, providerID string) ([]domain.ScheduledPayment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, account_id, beneficiary, amount_cents, scheduled_for, status, created_at
		 FROM scheduled_payments WHERE provider_id = $1 ORDER BY scheduled_for`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ScheduledPayment
	for rows.Next() {
		var sp domain.ScheduledPayment
		if err := rows.Scan(&sp.ID, &sp.AccountID, &sp.Beneficiary,
			&sp.AmountCents, &sp.ScheduledFor, &sp.Status, &sp.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sp)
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
