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
	ErrInvalidInput = errors.New("invalid input")
)

// Notification is an outbound message (email/webhook/in-app — sandbox
// dispatch marks it sent without a real channel).
type Notification struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	Channel    string `json:"channel"`
	Recipient  string `json:"recipient"`
	Subject    string `json:"subject,omitempty"`
	Body       string `json:"body"`
	Status     string `json:"status"`
	SentAt     string `json:"sentAt,omitempty"`
	CreatedAt  string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateNotification(ctx context.Context, n *Notification) error
	ListNotifications(ctx context.Context, providerID string) ([]Notification, error)
	DispatchPending(ctx context.Context, providerID, at string) (int64, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the notification use cases.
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

func (s *Service) CreateNotification(ctx context.Context, providerID, channel, recipient, subject, body string) (*Notification, error) {
	channel, recipient, body = strings.TrimSpace(channel), strings.TrimSpace(recipient), strings.TrimSpace(body)
	if providerID == "" || channel == "" || recipient == "" || body == "" {
		return nil, ErrInvalidInput
	}
	n := &Notification{
		ID: platform.NewID(), ProviderID: providerID, Channel: channel,
		Recipient: recipient, Subject: strings.TrimSpace(subject), Body: body,
		Status: "pending", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateNotification(ctx, n); err != nil {
		return nil, err
	}
	return n, nil
}

// NotifyEvent converts a consumed domain event into a notification.
// It is the consumer-side use case driven by the NATS adapter.
func (s *Service) NotifyEvent(ctx context.Context, providerID, event, payload string) (*Notification, error) {
	if providerID == "" {
		return nil, ErrInvalidInput
	}
	return s.CreateNotification(ctx, providerID, "event", providerID,
		"domain event: "+event, payload)
}

func (s *Service) ListNotifications(ctx context.Context, providerID string) ([]Notification, error) {
	return s.store.ListNotifications(ctx, providerID)
}

// DispatchPending is the sandbox dispatcher: every pending notification
// of the tenant is marked sent (no real channel is used).
func (s *Service) DispatchPending(ctx context.Context, providerID string) (int64, error) {
	if providerID == "" {
		return 0, ErrInvalidInput
	}
	return s.store.DispatchPending(ctx, providerID, nowRFC3339())
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
