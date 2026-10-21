package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
)

// Payment is a sandbox authorization; every payment is marked
// sandbox=true — real acquiring is a future adapter decision.
type Payment struct {
	ID             string `json:"id"`
	ProviderID     string `json:"providerId"`
	PartnerID      string `json:"partnerId,omitempty"`
	PersonID       string `json:"personId,omitempty"`
	Method         string `json:"method"`
	AmountCents    int64  `json:"amountCents"`
	Currency       string `json:"currency"`
	Status         string `json:"status"`
	Sandbox        bool   `json:"sandbox"`
	ExternalID     string `json:"externalId,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// Capture records a payment captured through a channel (digital or
// physical terminal).
type Capture struct {
	ID         string `json:"id"`
	TerminalID string `json:"terminalId,omitempty"`
	PaymentID  string `json:"paymentId"`
	Channel    string `json:"channel"`
	CreatedAt  string `json:"createdAt"`
}

// CaptureView joins a capture with its payment for listings.
type CaptureView struct {
	ID          string `json:"id"`
	TerminalID  string `json:"terminalId,omitempty"`
	PaymentID   string `json:"paymentId,omitempty"`
	PersonID    string `json:"personId,omitempty"`
	Method      string `json:"method"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Channel     string `json:"channel"`
	Status      string `json:"status"`
	Sandbox     bool   `json:"sandbox"`
	CreatedAt   string `json:"createdAt"`
}

var paymentMethods = map[string]bool{"card": true, "pix": true, "boleto": true}

var paymentFinalStatuses = map[string]bool{"captured": true, "cancelled": true, "failed": true}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreatePayment(ctx context.Context, p *Payment) error
	FindByIdempotencyKey(ctx context.Context, providerID, key string) (*Payment, *Capture, error)
	GetPayment(ctx context.Context, providerID, id string) (*Payment, error)
	ListPayments(ctx context.Context, providerID, status string) ([]Payment, error)
	SetPaymentStatus(ctx context.Context, providerID, id, status, at string) error
	CreateCapture(ctx context.Context, providerID string, c *Capture, idemKey string) error
	ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the charge use cases.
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

// CreatePayment authorizes a sandbox payment. Idempotent: a repeated
// idempotencyKey returns the existing payment with replayed=true.
func (s *Service) CreatePayment(ctx context.Context, providerID, partnerID, personID, method string, amountCents int64, currency, externalID, idemKey string) (*Payment, bool, error) {
	method = strings.ToLower(strings.TrimSpace(method))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if providerID == "" || !paymentMethods[method] || amountCents <= 0 {
		return nil, false, ErrInvalidInput
	}
	if currency == "" {
		currency = "BRL"
	}
	if idemKey != "" {
		if p, _, err := s.store.FindByIdempotencyKey(ctx, providerID, idemKey); err == nil {
			return p, true, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, false, err
		}
	}
	now := nowRFC3339()
	p := &Payment{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		PersonID: personID, Method: method, AmountCents: amountCents,
		Currency: currency, Status: "authorized", Sandbox: true,
		ExternalID: externalID, IdempotencyKey: idemKey,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreatePayment(ctx, p); err != nil {
		return nil, false, err
	}
	return p, false, nil
}

func (s *Service) GetPayment(ctx context.Context, providerID, id string) (*Payment, error) {
	return s.store.GetPayment(ctx, providerID, id)
}

func (s *Service) ListPayments(ctx context.Context, providerID, status string) ([]Payment, error) {
	return s.store.ListPayments(ctx, providerID, status)
}

func (s *Service) SetPaymentStatus(ctx context.Context, providerID, id, status string) error {
	if !paymentFinalStatuses[status] {
		return ErrInvalidInput
	}
	return s.store.SetPaymentStatus(ctx, providerID, id, status, nowRFC3339())
}

// CapturePayment atomically authorizes a payment and records the
// capture (monolith rule). Idempotent on the capture key.
func (s *Service) CapturePayment(ctx context.Context, providerID, terminalID, partnerID, personID, method string, amountCents int64, currency, channel, idemKey string) (*Payment, *Capture, bool, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		channel = "digital"
	}
	if channel != "digital" && channel != "physical" {
		return nil, nil, false, ErrInvalidInput
	}
	if idemKey != "" {
		if p, c, err := s.store.FindByIdempotencyKey(ctx, providerID, idemKey); err == nil {
			return p, c, true, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, nil, false, err
		}
	}
	p, _, err := s.CreatePayment(ctx, providerID, partnerID, personID, method, amountCents, currency, "", "")
	if err != nil {
		return nil, nil, false, err
	}
	c := &Capture{ID: platform.NewID(), TerminalID: terminalID, PaymentID: p.ID,
		Channel: channel, CreatedAt: nowRFC3339()}
	if err := s.store.CreateCapture(ctx, providerID, c, idemKey); err != nil {
		return nil, nil, false, err
	}
	return p, c, false, nil
}

func (s *Service) ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error) {
	return s.store.ListCaptures(ctx, providerID, personID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
