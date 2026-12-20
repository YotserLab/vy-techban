package domain

import (
	"context"
	"errors"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

// RecurringDebit is a monthly debit charged to a person (plan or
// ad-hoc). day_of_month is capped at 28 so every month has a run date.
type RecurringDebit struct {
	ID          string `json:"id"`
	PersonID    string `json:"personId"`
	PlanID      string `json:"planId,omitempty"`
	AmountCents int64  `json:"amountCents"`
	DayOfMonth  int    `json:"dayOfMonth"`
	Status      string `json:"status"`
	NextRun     string `json:"nextRun,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateRecurringDebit(ctx context.Context, providerID string, d *RecurringDebit) error
	ListRecurringDebits(ctx context.Context, providerID, personID string) ([]RecurringDebit, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the debit use cases.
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

func (s *Service) CreateRecurringDebit(ctx context.Context, providerID, personID, planID string, amountCents int64, dayOfMonth int) (*RecurringDebit, error) {
	// PAY-R10
	if providerID == "" || personID == "" || amountCents <= 0 || dayOfMonth < 1 || dayOfMonth > 28 {
		return nil, ErrInvalidInput
	}
	d := &RecurringDebit{
		ID: platform.NewID(), PersonID: personID, PlanID: planID,
		AmountCents: amountCents, DayOfMonth: dayOfMonth, Status: "active",
		NextRun: nowRFC3339(), CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateRecurringDebit(ctx, providerID, d); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) ListRecurringDebits(ctx context.Context, providerID, personID string) ([]RecurringDebit, error) {
	return s.store.ListRecurringDebits(ctx, providerID, personID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
