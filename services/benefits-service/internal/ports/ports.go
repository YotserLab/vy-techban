// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/benefits-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	PointsBalance(ctx context.Context, providerID, personID string) (string, int64, error)
	PostPointsEntry(ctx context.Context, providerID, accountID, direction string, points int64, reason string) (*domain.PointsEntry, error)
	CreatePlan(ctx context.Context, providerID, name, description string, monthlyCents int64) (*domain.Plan, error)
	ListPlans(ctx context.Context, providerID string) ([]domain.Plan, error)
	UpsertOffer(ctx context.Context, providerID, partnerName, title, category string, pointsCost, priceCents *int64, available bool) (*domain.Offer, error)
	ListOffers(ctx context.Context, providerID string) ([]domain.Offer, error)
	CreateConsent(ctx context.Context, providerID, offerID, personID, source string, granted bool) (*domain.OfferConsent, error)
	ListConsents(ctx context.Context, providerID, offerID string) ([]domain.OfferConsent, error)
}
