// Package ports declares the driving port consumed by inbound adapters.
// Driven ports are owned by the domain (internal/domain/service.go).
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/provider-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateProvider(ctx context.Context, slug, name string) (*domain.Provider, error)
	ProviderBySlug(ctx context.Context, slug string) (*domain.Provider, error)
	ListProviders(ctx context.Context) ([]domain.Provider, error)
	CreatePartner(ctx context.Context, providerID, slug, name string) (*domain.Partner, error)
	ListPartners(ctx context.Context, providerID string) ([]domain.Partner, error)
	SetPartnerStatus(ctx context.Context, providerID, id, status string) error
}
