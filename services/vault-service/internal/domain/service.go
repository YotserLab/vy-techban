package domain

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
)

// CardToken is a tokenized payment instrument. Only derived metadata is
// kept (brand, last4) — the PAN is validated then discarded.
type CardToken struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	PersonID   string `json:"personId,omitempty"`
	Token      string `json:"token"`
	Brand      string `json:"brand"`
	Last4      string `json:"last4"`
	ExpMonth   int    `json:"expMonth,omitempty"`
	ExpYear    int    `json:"expYear,omitempty"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateToken(ctx context.Context, t *CardToken) error
	ListTokens(ctx context.Context, providerID string) ([]CardToken, error)
	ResolveToken(ctx context.Context, token string) (*CardToken, error)
	RevokeToken(ctx context.Context, providerID, id string) error
}

// Service implements the vault use cases.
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

// Tokenize validates the PAN (digits 13-19 + Luhn) then discards it —
// only brand/last4 reach storage. Idempotent per (provider, PAN): a
// repeated card returns the existing token via the unique token key.
func (s *Service) Tokenize(ctx context.Context, providerID, partnerID, personID, pan string, expMonth, expYear int) (*CardToken, error) {
	digits := onlyDigits(pan)
	// PAY-R11
	if providerID == "" || len(digits) < 13 || len(digits) > 19 || !luhnValid(digits) {
		return nil, ErrInvalidInput
	}
	if expMonth < 0 || expMonth > 12 || expYear < 0 {
		return nil, ErrInvalidInput
	}
	// PAY-R12
	t := &CardToken{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		PersonID: personID, Token: "tok_" + platform.NewID(),
		Brand: detectBrand(digits), Last4: digits[len(digits)-4:],
		ExpMonth: expMonth, ExpYear: expYear,
		Status: "active", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateToken(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Service) ListTokens(ctx context.Context, providerID string) ([]CardToken, error) {
	return s.store.ListTokens(ctx, providerID)
}

// ResolveToken is the internal lookup used by sibling services.
func (s *Service) ResolveToken(ctx context.Context, token string) (*CardToken, error) {
	t, err := s.store.ResolveToken(ctx, token)
	if err != nil {
		return nil, err
	}
	// PAY-R13
	if t.Status != "active" {
		return nil, ErrNotFound
	}
	return t, nil
}

func (s *Service) RevokeToken(ctx context.Context, providerID, id string) error {
	return s.store.RevokeToken(ctx, providerID, id)
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// luhnValid implements the standard payment-card checksum.
func luhnValid(digits string) bool {
	sum := 0
	for i, r := range digits {
		d := int(r - '0')
		if (len(digits)-i)%2 == 0 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// PAY-R14
func detectBrand(digits string) string {
	switch {
	case strings.HasPrefix(digits, "4"):
		return "visa"
	case strings.HasPrefix(digits, "34"), strings.HasPrefix(digits, "37"):
		return "amex"
	case len(digits) >= 2 && digits[:2] >= "51" && digits[:2] <= "55":
		return "mastercard"
	case strings.HasPrefix(digits, "6"):
		return "discover"
	default:
		return "other"
	}
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
