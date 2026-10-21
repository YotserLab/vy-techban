// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	RecordEvent(ctx context.Context, providerID, stream, subject string, seq uint64, payload string) error
	ListEvents(ctx context.Context, providerID, subject string) ([]domain.AuditEvent, error)
}
