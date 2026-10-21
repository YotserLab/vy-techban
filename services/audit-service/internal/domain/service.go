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

// AuditEvent is one immutable row of the event trail, captured from a
// JetStream message of a sibling service.
type AuditEvent struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId,omitempty"`
	Stream     string `json:"stream"`
	Seq        uint64 `json:"seq"`
	Subject    string `json:"subject"`
	Payload    string `json:"payload"`
	ReceivedAt string `json:"receivedAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence. Note: no outbox — audit rows
// are terminal by definition (emitting an event per recorded event
// would loop back into the streams audit itself consumes).
type Store interface {
	Ping(ctx context.Context) error
	// Record appends an event; ErrConflict on (stream, seq) replay means
	// "already recorded" — callers treat it as success (idempotent).
	Record(ctx context.Context, e *AuditEvent) error
	List(ctx context.Context, providerID, subject string) ([]AuditEvent, error)
}

// Service implements the audit use cases.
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

// RecordEvent appends one consumed event to the trail. Duplicate
// deliveries (same stream+seq) are acknowledged silently.
func (s *Service) RecordEvent(ctx context.Context, providerID, stream, subject string, seq uint64, payload string) error {
	if stream == "" || subject == "" || seq == 0 {
		return ErrInvalidInput
	}
	e := &AuditEvent{
		ID: platform.NewID(), ProviderID: providerID, Stream: stream,
		Seq: seq, Subject: subject, Payload: payload, ReceivedAt: nowRFC3339(),
	}
	err := s.store.Record(ctx, e)
	if errors.Is(err, ErrConflict) {
		return nil // already recorded — at-least-once dedup
	}
	return err
}

// ListEvents reads the trail, optionally filtered by subject.
func (s *Service) ListEvents(ctx context.Context, providerID, subject string) ([]AuditEvent, error) {
	return s.store.List(ctx, providerID, subject)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
