package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrConflict            = errors.New("conflict")
	ErrInvalidInput        = errors.New("invalid input")
	ErrInsufficientBalance = errors.New("insufficient balance")
)

// Account is a settlement/operational wallet account owned by a
// provider, optionally linked to a person or white-label partner.
type Account struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PersonID   string `json:"personId,omitempty"`
	PartnerID  string `json:"partnerId,omitempty"`
	Kind       string `json:"kind"`
	Currency   string `json:"currency"`
	CreatedAt  string `json:"createdAt"`
}

// LedgerEntry is an immutable credit/debit posting. Balance is derived:
// credits positive, debits negative; a debit may never drive the
// balance negative.
type LedgerEntry struct {
	ID          string `json:"id"`
	AccountID   string `json:"accountId"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amountCents"`
	Reference   string `json:"reference,omitempty"`
	PaymentID   string `json:"paymentId,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// ScheduledPayment is a user-scheduled debit from a wallet account
// (portal feature; account must belong to the tenant).
type ScheduledPayment struct {
	ID           string `json:"id"`
	AccountID    string `json:"accountId"`
	Beneficiary  string `json:"beneficiary"`
	AmountCents  int64  `json:"amountCents"`
	ScheduledFor string `json:"scheduledFor"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateAccount(ctx context.Context, a *Account) error
	ListAccounts(ctx context.Context, providerID string) ([]Account, error)
	Balance(ctx context.Context, accountID string) (int64, error)
	PostEntry(ctx context.Context, providerID string, e *LedgerEntry) error
	ListEntries(ctx context.Context, providerID, accountID string) ([]LedgerEntry, error)
	AccountOwner(ctx context.Context, accountID string) (string, error)
	CreateScheduledPayment(ctx context.Context, providerID string, sp *ScheduledPayment, createdBy string) error
	ListScheduledPayments(ctx context.Context, providerID string) ([]ScheduledPayment, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the wallet use cases.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}

func (s *Service) CreateAccount(ctx context.Context, providerID, personID, partnerID, kind, currency string) (*Account, error) {
	kind, currency = strings.ToLower(strings.TrimSpace(kind)), strings.ToUpper(strings.TrimSpace(currency))
	// WAL-R01
	if providerID == "" {
		return nil, ErrInvalidInput
	}
	if kind == "" {
		kind = "settlement"
	}
	if currency == "" {
		currency = "BRL"
	}
	a := &Account{
		ID: platform.NewID(), ProviderID: providerID, PersonID: personID,
		PartnerID: partnerID, Kind: kind, Currency: currency, CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateAccount(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) ListAccounts(ctx context.Context, providerID string) ([]Account, error) {
	return s.store.ListAccounts(ctx, providerID)
}

func (s *Service) Balance(ctx context.Context, providerID, accountID string) (int64, error) {
	owner, err := s.store.AccountOwner(ctx, accountID)
	if err != nil {
		return 0, err
	}
	// WAL-R02
	if owner != providerID {
		return 0, ErrNotFound // cross-tenant reads are indistinguishable
	}
	return s.store.Balance(ctx, accountID)
}

// PostEntry appends an immutable ledger posting. The adapter checks
// sufficient balance for debits inside the same transaction.
func (s *Service) PostEntry(ctx context.Context, providerID, accountID, direction string, amountCents int64, reference, paymentID string) (*LedgerEntry, error) {
	// WAL-R03
	if direction != "credit" && direction != "debit" || amountCents <= 0 {
		return nil, ErrInvalidInput
	}
	e := &LedgerEntry{
		ID: platform.NewID(), AccountID: accountID, Direction: direction,
		AmountCents: amountCents, Reference: reference, PaymentID: paymentID,
		CreatedAt: nowRFC3339(),
	}
	if err := s.store.PostEntry(ctx, providerID, e); err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Service) ListEntries(ctx context.Context, providerID, accountID string) ([]LedgerEntry, error) {
	return s.store.ListEntries(ctx, providerID, accountID)
}

// CreateScheduledPayment schedules a future debit; the account must
// exist inside the tenant (monolith rule).
func (s *Service) CreateScheduledPayment(ctx context.Context, providerID, accountID, beneficiary string, amountCents int64, scheduledFor, createdBy string) (*ScheduledPayment, error) {
	beneficiary = strings.TrimSpace(beneficiary)
	// WAL-R07
	if providerID == "" || beneficiary == "" || amountCents <= 0 || scheduledFor == "" {
		return nil, ErrInvalidInput
	}
	owner, err := s.store.AccountOwner(ctx, accountID)
	if err != nil || owner != providerID {
		return nil, ErrNotFound
	}
	sp := &ScheduledPayment{
		ID: platform.NewID(), AccountID: accountID, Beneficiary: beneficiary,
		AmountCents: amountCents, ScheduledFor: scheduledFor,
		// WAL-R08
		Status: "scheduled", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateScheduledPayment(ctx, providerID, sp, createdBy); err != nil {
		return nil, err
	}
	return sp, nil
}

func (s *Service) ListScheduledPayments(ctx context.Context, providerID string) ([]ScheduledPayment, error) {
	return s.store.ListScheduledPayments(ctx, providerID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
