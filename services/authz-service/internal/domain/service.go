package domain

import (
	"context"
	"errors"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrUnknownRole  = errors.New("unknown role")
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
)

// MintInput carries the authenticated identity to be authorized.
type MintInput struct {
	UserID     string `json:"userId"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	Role       string `json:"role"`
	SessionID  string `json:"sessionId"`
}

// MintResult is the signed access token plus the granted scope list.
type MintResult struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	Scopes    []string  `json:"scopes"`
}

// Grant links a user to a wallet account for scoped reads (account_users
// in the monolith).
type Grant struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	UserID     string `json:"userId"`
	AccountID  string `json:"accountId"`
	CreatedAt  string `json:"createdAt"`
}

// Service implements the authorization use cases: token minting and
// account-grant checks.
type Service struct {
	store  Store
	secret string
	ttl    time.Duration
}

func NewService(store Store, secret string, ttl time.Duration) *Service {
	return &Service{store: store, secret: secret, ttl: ttl}
}

// Status is a placeholder use case proving the wiring end to end.
func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}

// IAM-R11/IAM-R12: minting requires a known role and non-empty identity, then embeds catalog scopes.
func (s *Service) MintToken(_ context.Context, in MintInput) (*MintResult, error) {
	if !KnownRole(in.Role) {
		return nil, ErrUnknownRole
	}
	if in.UserID == "" || in.ProviderID == "" || in.SessionID == "" {
		return nil, ErrInvalidInput
	}
	scopes := Scopes(in.Role)
	token, err := platform.MintToken(s.secret, platform.Claims{
		UserID:     in.UserID,
		ProviderID: in.ProviderID,
		PartnerID:  in.PartnerID,
		Role:       in.Role,
		SessionID:  in.SessionID,
		Scopes:     scopes,
	}, s.ttl)
	if err != nil {
		return nil, err
	}
	return &MintResult{
		Token:     token,
		ExpiresAt: time.Now().UTC().Add(s.ttl),
		Scopes:    scopes,
	}, nil
}

// ScopesForRole exposes the role→scope resolution for /me-style calls.
func (s *Service) ScopesForRole(_ context.Context, role string) ([]string, error) {
	if !KnownRole(role) {
		return nil, ErrUnknownRole
	}
	return Scopes(role), nil
}

// IAM-R13: account grants require tenant, user and account identifiers.
func (s *Service) CreateGrant(ctx context.Context, providerID, userID, accountID string) (*Grant, error) {
	if providerID == "" || userID == "" || accountID == "" {
		return nil, ErrInvalidInput
	}
	return s.store.CreateGrant(ctx, providerID, userID, accountID)
}

// ListGrants returns the accounts a user may read.
func (s *Service) ListGrants(ctx context.Context, providerID, userID string) ([]Grant, error) {
	return s.store.ListGrants(ctx, providerID, userID)
}

// RevokeGrant removes a grant by id within the caller's tenant.
func (s *Service) RevokeGrant(ctx context.Context, providerID, id string) error {
	return s.store.RevokeGrant(ctx, providerID, id)
}

// IAM-R13: grant checks are always scoped to the same tenant.
func (s *Service) CheckGrant(ctx context.Context, providerID, userID, accountID string) (bool, error) {
	if providerID == "" || userID == "" || accountID == "" {
		return false, ErrInvalidInput
	}
	return s.store.HasGrant(ctx, providerID, userID, accountID)
}
