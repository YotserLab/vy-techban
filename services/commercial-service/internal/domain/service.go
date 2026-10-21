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

// Representative is a sales rep/agent under a provider (optionally tied
// to a white-label partner and/or a portal user).
type Representative struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	UserID     string `json:"userId,omitempty"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// Proposal is a commercial proposal (tariff exceptions, special terms)
// going through a submit -> decide workflow.
type Proposal struct {
	ID          string `json:"id"`
	ProviderID  string `json:"providerId"`
	PartnerID   string `json:"partnerId,omitempty"`
	PersonID    string `json:"personId,omitempty"`
	Title       string `json:"title"`
	AmountCents *int64 `json:"amountCents,omitempty"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	CreatedBy   string `json:"createdBy"`
	DecidedBy   string `json:"decidedBy,omitempty"`
	DecidedAt   string `json:"decidedAt,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// Tariff is a versioned, multilevel commission/fee rule.
type Tariff struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	Name       string `json:"name"`
	Level      int    `json:"level"`
	PercentBps int    `json:"percentBps"`
	FixedCents int    `json:"fixedCents"`
	Version    int    `json:"version"`
	Active     bool   `json:"active"`
	CreatedAt  string `json:"createdAt"`
}

// Lead is a CRM funnel entry.
type Lead struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	Name       string `json:"name"`
	Region     string `json:"region,omitempty"`
	Stage      string `json:"stage"`
	OwnerID    string `json:"ownerId,omitempty"`
	Notes      string `json:"notes,omitempty"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// proposalSources maps a decision to the statuses it can be applied
// from (monolith rule: draft -> submitted|cancelled;
// submitted -> approved|rejected|cancelled).
var proposalSources = map[string][]string{
	"approved":  {"submitted"},
	"rejected":  {"submitted"},
	"cancelled": {"submitted", "draft"},
}

var leadStages = map[string]bool{
	"prospect": true, "contacted": true, "proposal": true,
	"negotiation": true, "won": true, "lost": true,
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateRepresentative(ctx context.Context, r *Representative) error
	ListRepresentatives(ctx context.Context, providerID string) ([]Representative, error)
	CreateProposal(ctx context.Context, p *Proposal) error
	ListProposals(ctx context.Context, providerID, status string) ([]Proposal, error)
	// DecideProposal applies the decision atomically when the current
	// status is in allowedFrom; otherwise ErrNotFound/ErrInvalidTransition.
	DecideProposal(ctx context.Context, providerID, id, status string, allowedFrom []string, actorID, reason, at string) error
	CreateTariff(ctx context.Context, t *Tariff) error
	ListTariffs(ctx context.Context, providerID string) ([]Tariff, error)
	CreateLead(ctx context.Context, l *Lead) error
	ListLeads(ctx context.Context, providerID, stage string) ([]Lead, error)
	SetLeadStage(ctx context.Context, providerID, id, stage, at string) error
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the commercial use cases.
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

func (s *Service) CreateRepresentative(ctx context.Context, providerID, partnerID, userID, name, code string) (*Representative, error) {
	name, code = strings.TrimSpace(name), strings.TrimSpace(code)
	if providerID == "" || name == "" || code == "" {
		return nil, ErrInvalidInput
	}
	r := &Representative{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		UserID: userID, Name: name, Code: code, Status: "active", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateRepresentative(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) ListRepresentatives(ctx context.Context, providerID string) ([]Representative, error) {
	return s.store.ListRepresentatives(ctx, providerID)
}

func (s *Service) CreateProposal(ctx context.Context, providerID, partnerID, personID, title string, amountCents *int64, createdBy string) (*Proposal, error) {
	title = strings.TrimSpace(title)
	if providerID == "" || title == "" {
		return nil, ErrInvalidInput
	}
	now := nowRFC3339()
	p := &Proposal{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		PersonID: personID, Title: title, AmountCents: amountCents,
		Status: "submitted", CreatedBy: createdBy, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateProposal(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) ListProposals(ctx context.Context, providerID, status string) ([]Proposal, error) {
	return s.store.ListProposals(ctx, providerID, status)
}

// DecideProposal applies approved/rejected/cancelled. The allowed source
// statuses are enforced atomically by the store (single conditional
// UPDATE) so a double decision cannot race through.
func (s *Service) DecideProposal(ctx context.Context, providerID, id, status, actorID, reason string) error {
	from, ok := proposalSources[status]
	if !ok {
		return ErrInvalidInput
	}
	return s.store.DecideProposal(ctx, providerID, id, status, from, actorID, reason, nowRFC3339())
}

func (s *Service) CreateTariff(ctx context.Context, providerID, partnerID, name string, level, percentBps, fixedCents, version int) (*Tariff, error) {
	name = strings.TrimSpace(name)
	if providerID == "" || name == "" || level < 0 || percentBps < 0 || percentBps > 10000 || fixedCents < 0 {
		return nil, ErrInvalidInput
	}
	if version <= 0 {
		version = 1
	}
	t := &Tariff{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Name: name, Level: level, PercentBps: percentBps, FixedCents: fixedCents,
		Version: version, Active: true, CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateTariff(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Service) ListTariffs(ctx context.Context, providerID string) ([]Tariff, error) {
	return s.store.ListTariffs(ctx, providerID)
}

func (s *Service) CreateLead(ctx context.Context, providerID, partnerID, name, region, notes, ownerID string) (*Lead, error) {
	name = strings.TrimSpace(name)
	if providerID == "" || name == "" {
		return nil, ErrInvalidInput
	}
	now := nowRFC3339()
	l := &Lead{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Name: name, Region: region, Stage: "prospect", OwnerID: ownerID,
		Notes: notes, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateLead(ctx, l); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Service) ListLeads(ctx context.Context, providerID, stage string) ([]Lead, error) {
	return s.store.ListLeads(ctx, providerID, stage)
}

func (s *Service) SetLeadStage(ctx context.Context, providerID, id, stage string) error {
	if !leadStages[stage] {
		return ErrInvalidInput
	}
	return s.store.SetLeadStage(ctx, providerID, id, stage, nowRFC3339())
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
