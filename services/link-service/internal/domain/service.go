package domain

import (
	"context"
	"errors"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
)

// PaymentLink is a tokenized sandbox checkout link (static or recurring).
type PaymentLink struct {
	ID          string `json:"id"`
	ProviderID  string `json:"providerId"`
	PartnerID   string `json:"partnerId,omitempty"`
	Kind        string `json:"kind"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Description string `json:"description,omitempty"`
	Token       string `json:"token"`
	Active      bool   `json:"active"`
	MaxUses     *int64 `json:"maxUses,omitempty"`
	Uses        int64  `json:"uses"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

var linkKinds = map[string]bool{"static": true, "recurring": true}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateLink(ctx context.Context, l *PaymentLink) error
	ListLinks(ctx context.Context, providerID string) ([]PaymentLink, error)
	ResolveLink(ctx context.Context, token, now string) (*PaymentLink, error)
	RevokeLink(ctx context.Context, providerID, id string) error
	// ConsumeUse increments uses atomically iff the link is still usable
	// (active AND under max_uses) and inserts the charge binding. Returns
	// ErrInvalidInput when the link was exhausted concurrently.
	ConsumeUse(ctx context.Context, providerID, linkID, paymentID, chargeID, at string) error
	ChargeExists(ctx context.Context, linkID, paymentID string) (bool, error)
	ListChargePaymentIDs(ctx context.Context, providerID, linkID string) ([]string, error)
}

// PaymentCreator is the driven port for the charge-service internal API.
// The payment itself is owned by charge-service; link only orchestrates.
type PaymentCreator interface {
	CreatePayment(ctx context.Context, req PaymentRequest) (PaymentResult, error)
}

// PaymentRequest mirrors the charge-service internal create contract.
type PaymentRequest struct {
	ProviderID     string `json:"providerId"`
	PartnerID      string `json:"partnerId"`
	PersonID       string `json:"personId"`
	Method         string `json:"method"`
	AmountCents    int64  `json:"amountCents"`
	Currency       string `json:"currency"`
	ExternalID     string `json:"externalId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// PaymentResult is the minimal projection link needs back.
type PaymentResult struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Replayed bool   `json:"replayed"`
}

// Service implements the link use cases.
type Service struct {
	store    Store
	payments PaymentCreator
}

func NewService(store Store, payments PaymentCreator) *Service {
	return &Service{store: store, payments: payments}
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

// CreateLink validates the link contract and generates a random token.
// kind ∈ {static,recurring}; amount > 0; expiresAt, when present, must
// be a future RFC3339 timestamp; maxUses > 0 when present.
func (s *Service) CreateLink(ctx context.Context, providerID, partnerID, kind string,
	amountCents int64, currency, description string, maxUses *int64, expiresAt string) (*PaymentLink, error) {
	// PAY-R06
	if providerID == "" || !linkKinds[kind] || amountCents <= 0 {
		return nil, ErrInvalidInput
	}
	// PAY-R06
	if maxUses != nil && *maxUses <= 0 {
		return nil, ErrInvalidInput
	}
	if expiresAt != "" {
		// PAY-R06
		t, err := time.Parse(time.RFC3339, expiresAt)
		if err != nil || !t.After(time.Now().UTC()) {
			return nil, ErrInvalidInput
		}
	}
	if currency == "" {
		currency = "BRL"
	}
	l := &PaymentLink{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Kind: kind, AmountCents: amountCents, Currency: currency,
		Description: description, Token: platform.NewID(), Active: true,
		MaxUses: maxUses, ExpiresAt: expiresAt, CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateLink(ctx, l); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Service) ListLinks(ctx context.Context, providerID string) ([]PaymentLink, error) {
	return s.store.ListLinks(ctx, providerID)
}

func (s *Service) RevokeLink(ctx context.Context, providerID, id string) error {
	return s.store.RevokeLink(ctx, providerID, id)
}

// PreviewLink resolves the token for the public checkout page — same
// guard as paying (unknown/expired → not found) but without consuming
// a use or creating a payment.
// PAY-R07
func (s *Service) PreviewLink(ctx context.Context, token string) (*PaymentLink, error) {
	return s.store.ResolveLink(ctx, token, nowRFC3339())
}

// PayByLink is the public checkout: resolve the token enforcing guards
// (unknown/expired → not found; revoked/exhausted → invalid), create a
// sandbox payment in charge-service, then consume a use and bind the
// charge — replayed idempotent payments do not consume uses.
func (s *Service) PayByLink(ctx context.Context, token, personID, method, externalID, idemKey string) (*PaymentLink, *PaymentResult, error) {
	// PAY-R08
	l, err := s.store.ResolveLink(ctx, token, nowRFC3339())
	if err != nil {
		return nil, nil, err
	}
	p, err := s.payments.CreatePayment(ctx, PaymentRequest{
		ProviderID: l.ProviderID, PartnerID: l.PartnerID, PersonID: personID,
		Method: method, AmountCents: l.AmountCents, Currency: l.Currency,
		ExternalID: externalID, IdempotencyKey: idemKey,
	})
	if err != nil {
		return nil, nil, err
	}
	// PAY-R09
	if p.Replayed {
		exists, err := s.store.ChargeExists(ctx, l.ID, p.ID)
		if err != nil {
			return nil, nil, err
		}
		if exists {
			return l, &p, nil // replay: do not consume another use
		}
	}
	if err := s.store.ConsumeUse(ctx, l.ProviderID, l.ID, p.ID,
		platform.NewID(), nowRFC3339()); err != nil {
		return nil, nil, err
	}
	l.Uses++
	return l, &p, nil
}

func (s *Service) ListCharges(ctx context.Context, providerID, linkID string) ([]string, error) {
	return s.store.ListChargePaymentIDs(ctx, providerID, linkID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
