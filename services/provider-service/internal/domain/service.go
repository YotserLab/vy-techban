package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInvalidTransition = errors.New("invalid status transition")
)

// Provider is the root tenant entity.
type Provider struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// Partner is a white-label operator under a provider.
type Partner struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateProvider(ctx context.Context, p *Provider) error
	GetProviderBySlug(ctx context.Context, slug string) (*Provider, error)
	ListProviders(ctx context.Context) ([]Provider, error)
	CreatePartner(ctx context.Context, p *Partner) error
	ListPartners(ctx context.Context, providerID string) ([]Partner, error)
	SetPartnerStatus(ctx context.Context, providerID, id, status string) error
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements tenancy use cases.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}

// TEN-R01: provider creation normalizes slug, requires name and starts active with global uniqueness.
func (s *Service) CreateProvider(ctx context.Context, slug, name string) (*Provider, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" || name == "" {
		return nil, ErrInvalidInput
	}
	p := &Provider{ID: platform.NewID(), Slug: slug, Name: name, Status: "active",
		CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.store.CreateProvider(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// TEN-R02: slug resolution uses the same normalized canonical tenant key.
func (s *Service) ProviderBySlug(ctx context.Context, slug string) (*Provider, error) {
	return s.store.GetProviderBySlug(ctx, strings.ToLower(slug))
}

func (s *Service) ListProviders(ctx context.Context) ([]Provider, error) {
	return s.store.ListProviders(ctx)
}

// TEN-R03: partner creation normalizes slug, starts active and enforces per-provider uniqueness.
func (s *Service) CreatePartner(ctx context.Context, providerID, slug, name string) (*Partner, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if providerID == "" || slug == "" || name == "" {
		return nil, ErrInvalidInput
	}
	p := &Partner{ID: platform.NewID(), ProviderID: providerID, Slug: slug, Name: name,
		Status: "active", CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.store.CreatePartner(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) ListPartners(ctx context.Context, providerID string) ([]Partner, error) {
	return s.store.ListPartners(ctx, providerID)
}

var partnerStatuses = map[string]bool{
	"active": true, "suspended": true, "offboarded": true,
}

// TEN-R04: partner status accepts only active, suspended or offboarded within the tenant.
func (s *Service) SetPartnerStatus(ctx context.Context, providerID, id, status string) error {
	if !partnerStatuses[status] {
		return ErrInvalidTransition
	}
	return s.store.SetPartnerStatus(ctx, providerID, id, status)
}
