package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInvalidTransition = errors.New("invalid transition")
)

// Contract kinds — the only financial products modeled (sandbox).
var contractKinds = map[string]bool{
	"insurance":      true,
	"capitalization": true,
	"credit":         true,
}

// Deterministic sandbox fee tables (basis points), ported from the
// monolith's offline adapters — no real provider calls ever.
var kindFeeBps = map[string]int64{
	"insurance":      350,
	"capitalization": 150,
	"credit":         500,
}

// Quote is a deterministic sandbox quote for a financial product.
type Quote struct {
	Kind         string `json:"kind"`
	AmountCents  int64  `json:"amountCents"`
	FeeBps       int64  `json:"feeBps"`
	PremiumCents int64  `json:"premiumCents"`
	Currency     string `json:"currency"`
	Reference    string `json:"reference"`
	Sandbox      bool   `json:"sandbox"`
}

// Contract is a product contract projection — quoted/active/cancelled.
type Contract struct {
	ID           string `json:"id"`
	ProviderID   string `json:"providerId"`
	Kind         string `json:"kind"`
	PersonID     string `json:"personId,omitempty"`
	ExternalRef  string `json:"externalRef,omitempty"`
	Status       string `json:"status"`
	PremiumCents *int64 `json:"premiumCents,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateContract(ctx context.Context, c *Contract) error
	ListContracts(ctx context.Context, providerID, kind string) ([]Contract, error)
	CancelContract(ctx context.Context, providerID, id string) error
}

// PersonChecker is the driven port for person-service's internal API.
type PersonChecker interface {
	PersonExists(ctx context.Context, providerID, personID string) (bool, error)
}

// Service implements the products use cases.
type Service struct {
	store       Store
	persons     PersonChecker
	feeStrategy ProductFeeStrategy
}

func NewService(store Store, persons PersonChecker) *Service {
	return NewServiceWithFeeStrategy(store, persons, nil)
}

func NewServiceWithFeeStrategy(store Store, persons PersonChecker, strategy ProductFeeStrategy) *Service {
	if strategy == nil {
		strategy = NewStaticProductFeeStrategy(kindFeeBps)
	}
	return &Service{store: store, persons: persons, feeStrategy: strategy}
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

// QuoteProduct returns a deterministic sandbox quote: premium =
// amount * feeBps / 10000, reference = sha256(personID|amount).
func (s *Service) QuoteProduct(_ context.Context, kind, personID string, amountCents int64) (*Quote, error) {
	// PRD-R01, PRD-R02
	fee, ok := s.feeStrategy.FeeBps(kind, amountCents)
	if !ok || amountCents <= 0 {
		return nil, ErrInvalidInput
	}
	return &Quote{
		Kind: kind, AmountCents: amountCents, FeeBps: fee,
		PremiumCents: amountCents * fee / 10000, Currency: "BRL",
		// PRD-R03
		Reference: sandboxReference(kindPrefix(kind), personID, amountCents),
		Sandbox:   true,
	}, nil
}

// IssueContract derives a deterministic issue reference from a quote
// (sandbox issuance — never a real provider call).
func (s *Service) IssueContract(_ context.Context, q Quote) (string, error) {
	// PRD-R04
	if q.AmountCents <= 0 || q.Reference == "" {
		return "", ErrInvalidInput
	}
	return sandboxReference(kindPrefix(q.Kind)+"-issue", q.Reference, q.AmountCents), nil
}

// CreateContract records a contract in "quoted" status; when personID is
// given it must exist in the tenant (person-service internal lookup).
func (s *Service) CreateContract(ctx context.Context, providerID, kind, personID, externalRef string, premiumCents *int64) (*Contract, error) {
	// PRD-R06
	if personID != "" {
		ok, err := s.persons.PersonExists(ctx, providerID, personID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotFound
		}
	}
	c, err := NewContractBuilder(providerID, kind).
		WithPerson(personID).
		WithExternalRef(externalRef).
		WithPremiumCents(premiumCents).
		Build()
	if err != nil {
		return nil, err
	}
	if err := s.store.CreateContract(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) ListContracts(ctx context.Context, providerID, kind string) ([]Contract, error) {
	return s.store.ListContracts(ctx, providerID, kind)
}

// CancelContract transitions quoted|active → cancelled (monolith rule).
func (s *Service) CancelContract(ctx context.Context, providerID, id string) error {
	return s.store.CancelContract(ctx, providerID, id)
}

func kindPrefix(kind string) string {
	if len(kind) < 3 {
		return kind
	}
	return kind[:3]
}

// sandboxReference derives a deterministic external reference so
// simulations are reproducible without any provider call.
func sandboxReference(prefix string, parts ...any) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%v|", p)
	}
	return "sandbox-" + prefix + "-" + hex.EncodeToString(h.Sum(nil))[:12]
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
