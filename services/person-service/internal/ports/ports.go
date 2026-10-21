// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreatePerson(ctx context.Context, providerID, partnerID, kind, name, document, email string) (*domain.Person, error)
	GetPerson(ctx context.Context, providerID, id string) (*domain.Person, error)
	ListPersons(ctx context.Context, providerID, q string) ([]domain.Person, error)
	AddRelationship(ctx context.Context, providerID, personID, relatedID, kind string) (*domain.Relationship, error)
	ListRelationships(ctx context.Context, providerID, personID string) ([]domain.Relationship, error)
}
