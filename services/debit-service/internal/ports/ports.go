// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/debit-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateRecurringDebit(ctx context.Context, providerID, personID, planID string, amountCents int64, dayOfMonth int) (*domain.RecurringDebit, error)
	ListRecurringDebits(ctx context.Context, providerID, personID string) ([]domain.RecurringDebit, error)
}
