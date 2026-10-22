// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/link-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateLink(ctx context.Context, providerID, partnerID, kind string,
		amountCents int64, currency, description string, maxUses *int64, expiresAt string) (*domain.PaymentLink, error)
	ListLinks(ctx context.Context, providerID string) ([]domain.PaymentLink, error)
	RevokeLink(ctx context.Context, providerID, id string) error
	PreviewLink(ctx context.Context, token string) (*domain.PaymentLink, error)
	PayByLink(ctx context.Context, token, personID, method, externalID, idemKey string) (*domain.PaymentLink, *domain.PaymentResult, error)
	ListCharges(ctx context.Context, providerID, linkID string) ([]string, error)
}
