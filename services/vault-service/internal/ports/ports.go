// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/vault-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	Tokenize(ctx context.Context, providerID, partnerID, personID, pan string, expMonth, expYear int) (*domain.CardToken, error)
	ListTokens(ctx context.Context, providerID string) ([]domain.CardToken, error)
	ResolveToken(ctx context.Context, token string) (*domain.CardToken, error)
	RevokeToken(ctx context.Context, providerID, id string) error
}
