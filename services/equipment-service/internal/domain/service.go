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

// Asset is a physical device tracked by the provider (POS hardware,
// routers, kiosks...). Lifecycle: stock -> assigned/active -> returned
// -> retired.
type Asset struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	PartnerID  string `json:"partnerId,omitempty"`
	Kind       string `json:"kind"`
	Serial     string `json:"serial"`
	Model      string `json:"model,omitempty"`
	Status     string `json:"status"`
	AssignedTo string `json:"assignedTo,omitempty"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// Terminal is a payment acceptance point (POS/SmartPOS), optionally
// bound to a tracked asset.
type Terminal struct {
	ID           string `json:"id"`
	ProviderID   string `json:"providerId"`
	PartnerID    string `json:"partnerId,omitempty"`
	AssetID      string `json:"assetId,omitempty"`
	Label        string `json:"label"`
	Capabilities string `json:"capabilities"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

var assetStatuses = map[string]bool{
	"stock": true, "assigned": true, "active": true,
	"returned": true, "retired": true,
}

var terminalCapabilities = map[string]bool{
	"card": true, "contactless": true, "pix": true, "qr": true,
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateAsset(ctx context.Context, a *Asset) error
	ListAssets(ctx context.Context, providerID, status string) ([]Asset, error)
	SetAssetStatus(ctx context.Context, providerID, id, status, assignedTo, at string) error
	CreateTerminal(ctx context.Context, t *Terminal) error
	ListTerminals(ctx context.Context, providerID string) ([]Terminal, error)
	GetTerminal(ctx context.Context, providerID, id string) (*Terminal, error)
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the equipment use cases.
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

// EQP-R01: asset creation normalizes kind, requires serial, starts in stock and enforces tenant serial uniqueness.
func (s *Service) CreateAsset(ctx context.Context, providerID, partnerID, kind, serial, model string) (*Asset, error) {
	kind, serial = strings.ToLower(strings.TrimSpace(kind)), strings.TrimSpace(serial)
	if providerID == "" || kind == "" || serial == "" {
		return nil, ErrInvalidInput
	}
	now := nowRFC3339()
	a := &Asset{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		Kind: kind, Serial: serial, Model: strings.TrimSpace(model),
		Status: "stock", CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateAsset(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) ListAssets(ctx context.Context, providerID, status string) ([]Asset, error) {
	return s.store.ListAssets(ctx, providerID, status)
}

// EQP-R02: asset status is limited to the documented lifecycle and stays tenant scoped.
func (s *Service) SetAssetStatus(ctx context.Context, providerID, id, status, assignedTo string) error {
	if !assetStatuses[status] {
		return ErrInvalidInput
	}
	return s.store.SetAssetStatus(ctx, providerID, id, status, assignedTo, nowRFC3339())
}

// EQP-R03/EQP-R04: terminals require unique labels per tenant and accept only the closed capability catalog.
func (s *Service) CreateTerminal(ctx context.Context, providerID, partnerID, assetID, label string, capabilities []string) (*Terminal, error) {
	label = strings.TrimSpace(label)
	if providerID == "" || label == "" {
		return nil, ErrInvalidInput
	}
	for _, c := range capabilities {
		if !terminalCapabilities[strings.ToLower(strings.TrimSpace(c))] {
			return nil, ErrInvalidInput
		}
	}
	caps := strings.Join(capabilities, ",")
	if caps == "" {
		caps = "card"
	}
	t := &Terminal{
		ID: platform.NewID(), ProviderID: providerID, PartnerID: partnerID,
		AssetID: assetID, Label: label, Capabilities: caps,
		Status: "registered", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateTerminal(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Service) ListTerminals(ctx context.Context, providerID string) ([]Terminal, error) {
	return s.store.ListTerminals(ctx, providerID)
}

// EQP-R05: terminal reads are tenant scoped.
func (s *Service) GetTerminal(ctx context.Context, providerID, id string) (*Terminal, error) {
	return s.store.GetTerminal(ctx, providerID, id)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
