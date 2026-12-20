package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
)

// Person is a customer directory entry (PF/PJ) inside a provider tenant.
// PartnerID is set when the person is scoped to a white-label partner.
type Person struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Document   string `json:"document"`
	Email      string `json:"email,omitempty"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// Relationship links two persons of the same tenant (socio, procurador,
// representante legal...). ListRelationships reads both directions.
type Relationship struct {
	ID        string `json:"id"`
	PersonID  string `json:"personId"`
	RelatedID string `json:"relatedId"`
	Kind      string `json:"kind"`
	CreatedAt string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreatePerson(ctx context.Context, p *Person) error
	GetPerson(ctx context.Context, providerID, id string) (*Person, error)
	ListPersons(ctx context.Context, providerID, q string) ([]Person, error)
	CreateRelationship(ctx context.Context, providerID string, r *Relationship) error
	ListRelationships(ctx context.Context, providerID, personID string) ([]Relationship, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the directory use cases.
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

// TEN-R05/TEN-R06/TEN-R10: person creation stores only directory fields, validates kind and keeps document uniqueness per tenant.
func (s *Service) CreatePerson(ctx context.Context, providerID, partnerID, kind, name, document, email string) (*Person, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	name = strings.TrimSpace(name)
	document = strings.TrimSpace(document)
	if providerID == "" || name == "" || document == "" {
		return nil, ErrInvalidInput
	}
	if kind != "pf" && kind != "pj" {
		return nil, ErrInvalidInput
	}
	p := &Person{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Kind: kind, Name: name, Document: document, Email: strings.TrimSpace(email),
		Status: "active", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreatePerson(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// TEN-R07: person reads are filtered by provider tenant.
func (s *Service) GetPerson(ctx context.Context, providerID, id string) (*Person, error) {
	return s.store.GetPerson(ctx, providerID, id)
}

// TEN-R07: person searches are filtered by provider tenant.
func (s *Service) ListPersons(ctx context.Context, providerID, q string) ([]Person, error) {
	return s.store.ListPersons(ctx, providerID, q)
}

// TEN-R08: relationships require distinct persons existing in the same tenant and a non-empty kind.
func (s *Service) AddRelationship(ctx context.Context, providerID, personID, relatedID, kind string) (*Relationship, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if providerID == "" || kind == "" || personID == relatedID {
		return nil, ErrInvalidInput
	}
	for _, id := range []string{personID, relatedID} {
		if _, err := s.store.GetPerson(ctx, providerID, id); err != nil {
			return nil, ErrNotFound
		}
	}
	r := &Relationship{
		ID: platform.NewID(), PersonID: personID, RelatedID: relatedID,
		Kind: kind, CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateRelationship(ctx, providerID, r); err != nil {
		return nil, err
	}
	return r, nil
}

// TEN-R09: relationship listing exposes links in both directions inside the tenant.
func (s *Service) ListRelationships(ctx context.Context, providerID, personID string) ([]Relationship, error) {
	if providerID == "" || personID == "" {
		return nil, ErrInvalidInput
	}
	return s.store.ListRelationships(ctx, providerID, personID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
