// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/commercial-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateRepresentative(ctx context.Context, providerID, partnerID, userID, name, code string) (*domain.Representative, error)
	ListRepresentatives(ctx context.Context, providerID string) ([]domain.Representative, error)
	CreateProposal(ctx context.Context, providerID, partnerID, personID, title string, amountCents *int64, createdBy string) (*domain.Proposal, error)
	ListProposals(ctx context.Context, providerID, status string) ([]domain.Proposal, error)
	DecideProposal(ctx context.Context, providerID, id, status, actorID, reason string) error
	CreateTariff(ctx context.Context, providerID, partnerID, name string, level, percentBps, fixedCents, version int) (*domain.Tariff, error)
	ListTariffs(ctx context.Context, providerID string) ([]domain.Tariff, error)
	CreateLead(ctx context.Context, providerID, partnerID, name, region, notes, ownerID string) (*domain.Lead, error)
	ListLeads(ctx context.Context, providerID, stage string) ([]domain.Lead, error)
	SetLeadStage(ctx context.Context, providerID, id, stage string) error
}
