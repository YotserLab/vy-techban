package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInvalidTransition = errors.New("invalid transition")
	ErrUnavailable       = errors.New("command bus unavailable")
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

// Refund is a full sandbox refund of one captured payment.
type Refund struct {
	ID             string `json:"id"`
	ProviderID     string `json:"providerId"`
	PaymentID      string `json:"paymentId"`
	AmountCents    int64  `json:"amountCents"`
	Status         string `json:"status"`
	IdempotencyKey string `json:"idempotencyKey"`
	CreatedAt      string `json:"createdAt"`
	ProcessedAt    string `json:"processedAt,omitempty"`
}

var paymentMethods = map[string]bool{"card": true, "pix": true, "boleto": true}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreatePayment(ctx context.Context, p *Payment) error
	FindByIdempotencyKey(ctx context.Context, providerID, key string) (*Payment, *Capture, error)
	GetPayment(ctx context.Context, providerID, id string) (*Payment, error)
	ListPayments(ctx context.Context, providerID, status string) ([]Payment, error)
	SetPaymentStatus(ctx context.Context, providerID, id, status string, allowedFrom []string, at string) error
	CreateCapturedPayment(ctx context.Context, providerID string, p *Payment, c *Capture, idemKey string) error
	FindRefundByIdempotencyKey(ctx context.Context, providerID, key string) (*Refund, error)
	CreateRefundAndMarkPayment(ctx context.Context, refund *Refund) error
	ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the charge use cases.
type Service struct {
	store    Store
	acquirer AcquirerFactory
	commands CommandBus
}

func NewService(store Store) *Service {
	return NewServiceWithAcquirer(store, nil)
}

func NewServiceWithCommands(store Store, commands CommandBus) *Service {
	svc := NewServiceWithAcquirer(store, nil)
	svc.commands = commands
	return svc
}

func NewServiceWithAcquirer(store Store, acquirer AcquirerFactory) *Service {
	if acquirer == nil {
		acquirer = NewSandboxAcquirerFactory(nil)
	}
	return &Service{store: store, acquirer: acquirer}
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
	// PAY-R01
	if providerID == "" || !paymentMethods[method] || amountCents <= 0 {
		return nil, false, ErrInvalidInput
	}
	if currency == "" {
		currency = "BRL"
	}
	handler, err := s.acquirer.Method(method)
	if err != nil {
		return nil, false, err
	}
	authorization, err := handler.Authorize(AcquirerRequest{AmountCents: amountCents, Currency: currency})
	if err != nil {
		return nil, false, err
	}
	// PAY-R02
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
		Currency: currency, Status: authorization.Status, Sandbox: true,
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
	// PAY-R03
	allowedFrom, ok := manualPaymentSourcesByTarget[status]
	if !ok {
		return ErrInvalidInput
	}
	return s.store.SetPaymentStatus(ctx, providerID, id, status, allowedFrom, nowRFC3339())
}

// CapturePayment atomically creates a captured payment and records the
// capture. Idempotent on the capture key.
func (s *Service) CapturePayment(ctx context.Context, providerID, terminalID, partnerID, personID, method string, amountCents int64, currency, channel, idemKey string) (*Payment, *Capture, bool, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		channel = "digital"
	}
	// PAY-R04
	if channel != "digital" && channel != "physical" {
		return nil, nil, false, ErrInvalidInput
	}
	// PAY-R05
	if idemKey != "" {
		if p, c, err := s.store.FindByIdempotencyKey(ctx, providerID, idemKey); err == nil {
			return p, c, true, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, nil, false, err
		}
	}
	method = strings.ToLower(strings.TrimSpace(method))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	// PAY-R01, PAY-R04
	if providerID == "" || !paymentMethods[method] || amountCents <= 0 {
		return nil, nil, false, ErrInvalidInput
	}
	if currency == "" {
		currency = "BRL"
	}
	handler, err := s.acquirer.Method(method)
	if err != nil {
		return nil, nil, false, err
	}
	captured, err := handler.Capture(AcquirerRequest{AmountCents: amountCents, Currency: currency})
	if err != nil {
		return nil, nil, false, err
	}
	now := nowRFC3339()
	p := &Payment{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		PersonID: personID, Method: method, AmountCents: amountCents,
		Currency: currency, Status: captured.Status, Sandbox: true,
		CreatedAt: now, UpdatedAt: now,
	}
	c := &Capture{ID: platform.NewID(), TerminalID: terminalID, PaymentID: p.ID,
		Channel: channel, CreatedAt: now}
	// PAY-R04
	if err := s.store.CreateCapturedPayment(ctx, providerID, p, c, idemKey); err != nil {
		return nil, nil, false, err
	}
	return p, c, false, nil
}

// EnqueueTransaction validates and queues an asynchronous sandbox payment
// creation command. The synchronous payment endpoint remains unchanged.
func (s *Service) EnqueueTransaction(ctx context.Context, providerID, partnerID, personID, method string, amountCents int64, currency, externalID, idemKey string) (*CommandReceipt, error) {
	if s.commands == nil {
		return nil, ErrUnavailable
	}
	method = normalizeCommandMethod(method)
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = "BRL"
	}
	command := CommandEnvelope{
		ID: platform.NewID(), Type: CommandTypeTransaction, IdempotencyKey: idemKey,
		ProviderID: providerID, PartnerID: partnerID, PersonID: personID,
		Method: method, AmountCents: amountCents, Currency: currency, ExternalID: externalID,
	}
	// PAY-R15a
	if err := command.Validate(); err != nil {
		return nil, err
	}
	if err := s.commands.Enqueue(ctx, command); err != nil {
		return nil, err
	}
	return &CommandReceipt{ID: command.ID, Type: command.Type, Status: "queued"}, nil
}

// EnqueueRefund validates the current payment state and queues a full
// sandbox refund command.
func (s *Service) EnqueueRefund(ctx context.Context, providerID, paymentID, idemKey string) (*CommandReceipt, error) {
	if s.commands == nil {
		return nil, ErrUnavailable
	}
	command := CommandEnvelope{
		ID: platform.NewID(), Type: CommandTypeRefund, IdempotencyKey: idemKey,
		ProviderID: providerID, PaymentID: paymentID,
	}
	// PAY-R15a
	if err := command.Validate(); err != nil {
		return nil, err
	}
	// PAY-R15c
	if existing, err := s.store.FindRefundByIdempotencyKey(ctx, providerID, idemKey); err == nil {
		if existing.PaymentID != paymentID {
			return nil, ErrConflict
		}
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	payment, err := s.store.GetPayment(ctx, providerID, paymentID)
	if err != nil {
		return nil, err
	}
	// PAY-R15b, PAY-R15c
	if !canRefundPayment(payment.Status) {
		if payment.Status != "refunded" {
			return nil, ErrInvalidTransition
		}
		if existing, err := s.store.FindRefundByIdempotencyKey(ctx, providerID, idemKey); err != nil || existing.PaymentID != paymentID {
			return nil, ErrInvalidTransition
		}
	}
	if err := s.commands.Enqueue(ctx, command); err != nil {
		return nil, err
	}
	return &CommandReceipt{ID: command.ID, Type: command.Type, Status: "queued"}, nil
}

// RefundPayment executes a full refund atomically. The idempotency key is
// mandatory because command redelivery is expected in normal operation.
func (s *Service) RefundPayment(ctx context.Context, providerID, paymentID, idemKey string) (*Refund, bool, error) {
	// PAY-R15a
	if providerID == "" || paymentID == "" || idemKey == "" {
		return nil, false, ErrInvalidInput
	}
	// PAY-R15c
	if existing, err := s.store.FindRefundByIdempotencyKey(ctx, providerID, idemKey); err == nil {
		return existing, true, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	payment, err := s.store.GetPayment(ctx, providerID, paymentID)
	if err != nil {
		return nil, false, err
	}
	// PAY-R15b
	if !canRefundPayment(payment.Status) {
		return nil, false, ErrInvalidTransition
	}
	handler, err := s.acquirer.Method(payment.Method)
	if err != nil {
		return nil, false, err
	}
	if _, err := handler.Refund(AcquirerRequest{AmountCents: payment.AmountCents, Currency: payment.Currency}); err != nil {
		return nil, false, err
	}
	now := nowRFC3339()
	refund := &Refund{
		ID: platform.NewID(), ProviderID: providerID, PaymentID: paymentID,
		AmountCents: payment.AmountCents, Status: "processed", IdempotencyKey: idemKey,
		CreatedAt: now, ProcessedAt: now,
	}
	if err := s.store.CreateRefundAndMarkPayment(ctx, refund); err != nil {
		if errors.Is(err, ErrConflict) {
			if existing, lookupErr := s.store.FindRefundByIdempotencyKey(ctx, providerID, idemKey); lookupErr == nil {
				return existing, true, nil
			}
		}
		return nil, false, err
	}
	return refund, false, nil
}

func (s *Service) ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error) {
	return s.store.ListCaptures(ctx, providerID, personID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
