package domain

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrConflict            = errors.New("conflict")
	ErrInvalidInput        = errors.New("invalid input")
	ErrInsufficientBalance = errors.New("insufficient points")
)

// PointsAccount accumulates TechBanPoints for a person (sandbox).
type PointsAccount struct {
	ID        string `json:"id"`
	PersonID  string `json:"personId"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"createdAt"`
}

// PointsEntry is an immutable points movement (earn/redeem/expire).
type PointsEntry struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Direction string `json:"direction"`
	Points    int64  `json:"points"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// Plan is a recurring-benefit plan (used by debit-service plan_id).
type Plan struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	MonthlyCents int64  `json:"monthlyCents"`
	Active       bool   `json:"active"`
}

// Offer is a marketplace catalog item (points or cents priced).
type Offer struct {
	ID          string `json:"id"`
	PartnerName string `json:"partnerName"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	PointsCost  *int64 `json:"pointsCost,omitempty"`
	PriceCents  *int64 `json:"priceCents,omitempty"`
	Available   bool   `json:"available"`
}

// OfferConsent records LGPD traceability for offer acquisition.
type OfferConsent struct {
	ID        string `json:"id"`
	OfferID   string `json:"offerId"`
	PersonID  string `json:"personId"`
	Source    string `json:"source"`
	Granted   bool   `json:"granted"`
	CreatedAt string `json:"createdAt"`
}

var pointsDirections = map[string]bool{"earn": true, "redeem": true, "expire": true}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	PointsAccount(ctx context.Context, providerID, personID, id, at string) (string, int64, error)
	PostPointsEntry(ctx context.Context, providerID string, e *PointsEntry) error
	CreatePlan(ctx context.Context, providerID string, p *Plan) error
	ListPlans(ctx context.Context, providerID string) ([]Plan, error)
	UpsertOffer(ctx context.Context, providerID string, o *Offer) error
	ListOffers(ctx context.Context, providerID string) ([]Offer, error)
	OfferExists(ctx context.Context, providerID, offerID string) (bool, error)
	CreateConsent(ctx context.Context, providerID string, c *OfferConsent) error
	ListConsents(ctx context.Context, providerID, offerID string) ([]OfferConsent, error)
}

// PersonChecker is the driven port for person-service's internal API
// (consent validation is cross-service).
type PersonChecker interface {
	PersonExists(ctx context.Context, providerID, personID string) (bool, error)
}

// Service implements the benefits use cases.
type Service struct {
	store   Store
	persons PersonChecker
}

func NewService(store Store, persons PersonChecker) *Service {
	return &Service{store: store, persons: persons}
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

// BEN-R01: balance reads auto-provision the tenant/person points account on first use.
func (s *Service) PointsBalance(ctx context.Context, providerID, personID string) (string, int64, error) {
	if providerID == "" || personID == "" {
		return "", 0, ErrInvalidInput
	}
	return s.store.PointsAccount(ctx, providerID, personID, platform.NewID(), nowRFC3339())
}

// BEN-R02: only positive earn/redeem/expire entries are valid and non-earn balance checks stay transactional.
func (s *Service) PostPointsEntry(ctx context.Context, providerID, accountID, direction string, points int64, reason string) (*PointsEntry, error) {
	if providerID == "" || !pointsDirections[direction] || points <= 0 {
		return nil, ErrInvalidInput
	}
	e := &PointsEntry{
		ID: platform.NewID(), AccountID: accountID, Direction: direction,
		Points: points, Reason: reason, CreatedAt: nowRFC3339(),
	}
	if err := s.store.PostPointsEntry(ctx, providerID, e); err != nil {
		return nil, err
	}
	return e, nil
}

// BEN-R03: plans require a tenant-scoped unique trimmed name and non-negative monthly amount.
func (s *Service) CreatePlan(ctx context.Context, providerID, name, description string, monthlyCents int64) (*Plan, error) {
	name = strings.TrimSpace(name)
	if providerID == "" || name == "" || monthlyCents < 0 {
		return nil, ErrInvalidInput
	}
	p := &Plan{ID: platform.NewID(), Name: name, Description: description,
		MonthlyCents: monthlyCents, Active: true}
	if err := s.store.CreatePlan(ctx, providerID, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) ListPlans(ctx context.Context, providerID string) ([]Plan, error) {
	return s.store.ListPlans(ctx, providerID)
}

// BEN-R04: offer upsert uses provider, partner name and title as the idempotency key.
func (s *Service) UpsertOffer(ctx context.Context, providerID, partnerName, title, category string, pointsCost, priceCents *int64, available bool) (*Offer, error) {
	if providerID == "" || partnerName == "" || title == "" || category == "" {
		return nil, ErrInvalidInput
	}
	o := &Offer{ID: platform.NewID(), PartnerName: partnerName, Title: title,
		Category: category, PointsCost: pointsCost, PriceCents: priceCents, Available: available}
	if err := s.store.UpsertOffer(ctx, providerID, o); err != nil {
		return nil, err
	}
	return o, nil
}

func (s *Service) ListOffers(ctx context.Context, providerID string) ([]Offer, error) {
	return s.store.ListOffers(ctx, providerID)
}

// BEN-R05/BEN-R06: consent requires same-tenant offer/person existence and stores only traceability fields.
func (s *Service) CreateConsent(ctx context.Context, providerID, offerID, personID, source string, granted bool) (*OfferConsent, error) {
	if providerID == "" || offerID == "" || personID == "" || source == "" {
		return nil, ErrInvalidInput
	}
	ok, err := s.store.OfferExists(ctx, providerID, offerID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	ok, err = s.persons.PersonExists(ctx, providerID, personID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	c := &OfferConsent{ID: platform.NewID(), OfferID: offerID, PersonID: personID,
		Source: source, Granted: granted, CreatedAt: nowRFC3339()}
	if err := s.store.CreateConsent(ctx, providerID, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) ListConsents(ctx context.Context, providerID, offerID string) ([]OfferConsent, error) {
	return s.store.ListConsents(ctx, providerID, offerID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
