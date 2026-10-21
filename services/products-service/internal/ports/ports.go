// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/products-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	QuoteProduct(ctx context.Context, kind, personID string, amountCents int64) (*domain.Quote, error)
	IssueContract(ctx context.Context, q domain.Quote) (string, error)
	CreateContract(ctx context.Context, providerID, kind, personID, externalRef string, premiumCents *int64) (*domain.Contract, error)
	ListContracts(ctx context.Context, providerID, kind string) ([]domain.Contract, error)
	CancelContract(ctx context.Context, providerID, id string) error
}
