// Package ports declares the driving port: the use-case surface consumed
// by inbound adapters (HTTP router, NATS consumers). Driven ports are
// owned by the domain (see internal/domain/ports.go) — Go interfaces live
// on the consumer side, which also avoids import cycles.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/authz-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	MintToken(ctx context.Context, in domain.MintInput) (*domain.MintResult, error)
	ScopesForRole(ctx context.Context, role string) ([]string, error)
	CreateGrant(ctx context.Context, providerID, userID, accountID string) (*domain.Grant, error)
	ListGrants(ctx context.Context, providerID, userID string) ([]domain.Grant, error)
	RevokeGrant(ctx context.Context, providerID, id string) error
	CheckGrant(ctx context.Context, providerID, userID, accountID string) (bool, error)
}
