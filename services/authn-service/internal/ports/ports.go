// Package ports declares the driving port consumed by inbound adapters.
// Driven ports are owned by the domain (internal/domain/service.go).
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	Login(ctx context.Context, providerSlug, email, password, mfaCode string) (*domain.LoginResult, error)
	Logout(ctx context.Context, sessionID string) error
	Introspect(ctx context.Context, sessionID string) (*domain.User, error)
	GetUser(ctx context.Context, id string) (*domain.User, error)
	CreateUser(ctx context.Context, actorRole, providerID, partnerID, email, name, password, role string) (*domain.User, error)
	BootstrapUser(ctx context.Context, providerSlug, email, name, password, role string) (*domain.User, error)
	ListUsers(ctx context.Context, providerID, q string) ([]domain.User, error)
	SetUserStatus(ctx context.Context, providerID, id, status string) error
	RevokeUserSessions(ctx context.Context, providerID, userID string) error
	EnrollMFA(ctx context.Context, userID string) (string, error)
	ConfirmMFA(ctx context.Context, userID, code string) error
	CreateInvite(ctx context.Context, providerID, email, role, createdBy string) (*domain.Invite, error)
	ListInvites(ctx context.Context, providerID string) ([]domain.Invite, error)
	RevokeInvite(ctx context.Context, providerID, id string) error
	ResolveInvite(ctx context.Context, token string) (*domain.Invite, error)
	AcceptInvite(ctx context.Context, token, name, password string) (*domain.User, error)
}
