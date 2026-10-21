// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/equipment-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateAsset(ctx context.Context, providerID, partnerID, kind, serial, model string) (*domain.Asset, error)
	ListAssets(ctx context.Context, providerID, status string) ([]domain.Asset, error)
	SetAssetStatus(ctx context.Context, providerID, id, status, assignedTo string) error
	CreateTerminal(ctx context.Context, providerID, partnerID, assetID, label string, capabilities []string) (*domain.Terminal, error)
	ListTerminals(ctx context.Context, providerID string) ([]domain.Terminal, error)
	GetTerminal(ctx context.Context, providerID, id string) (*domain.Terminal, error)
}
