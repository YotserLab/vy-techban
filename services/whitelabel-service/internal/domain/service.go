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

// Setting is a versioned key/value owned by a provider or partner.
// Every upsert bumps version and appends to setting_history.
type Setting struct {
	ID        string `json:"id"`
	OwnerKind string `json:"ownerKind"`
	OwnerID   string `json:"ownerId"`
	Key       string `json:"key"`
	Value     string `json:"value"`
	Version   int    `json:"version"`
	UpdatedBy string `json:"updatedBy,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// allowedSettingKeys is the closed catalog of white-label settings.
var allowedSettingKeys = map[string]bool{
	"brand.name": true, "brand.logo_url": true, "brand.primary_color": true,
	"brand.secondary_color": true, "brand.domain": true, "brand.favicon_url": true,
	"locale.language": true, "locale.currency": true, "locale.timezone": true,
	"locale.date_format": true, "locale.country": true,
	"catalog.mcc": true, "catalog.brand": true, "catalog.acquirer": true, "catalog.bank": true,
	"config.support_email": true, "config.support_phone": true, "config.default_tariff_level": true,
	"whitelabel.tagline": true, "whitelabel.footer": true, "whitelabel.theme": true,
}

// refKinds are the supported provider reference catalog kinds.
var refKinds = map[string]bool{
	"brand": true, "arrangement": true, "bank": true, "acquirer": true, "mcc": true,
}

// Ref is a per-tenant catalog entry (payment brands, banks, MCCs...).
type Ref struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Meta      string `json:"meta"`
	Active    bool   `json:"active"`
	CreatedAt string `json:"createdAt"`
}

// MaintenanceWindow is a scheduled maintenance interval; lifecycle
// scheduled|active -> closed.
type MaintenanceWindow struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerId"`
	Title      string `json:"title"`
	StartsAt   string `json:"startsAt"`
	EndsAt     string `json:"endsAt"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	UpsertSetting(ctx context.Context, s *Setting) error
	ListSettings(ctx context.Context, ownerKind, ownerID string) ([]Setting, error)
	SettingHistory(ctx context.Context, ownerKind, ownerID, key string) ([]Setting, error)
	CurrentVersion(ctx context.Context, ownerKind, ownerID, key string) (id string, version int, err error)
	CreateRef(ctx context.Context, providerID string, r *Ref) error
	ListRefs(ctx context.Context, providerID, kind string) ([]Ref, error)
	UpdateRef(ctx context.Context, providerID, id string, name *string, active *bool) (*Ref, error)
	CreateWindow(ctx context.Context, w *MaintenanceWindow) error
	ListWindows(ctx context.Context, providerID string) ([]MaintenanceWindow, error)
	CloseWindow(ctx context.Context, providerID, id string) error
}

// Publisher is the driven port for domain events.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the white-label use cases.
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

// WHL-R01/WHL-R02: settings use a closed key catalog, bounded values and monotonically versioned history.
func (s *Service) UpsertSetting(ctx context.Context, ownerKind, ownerID, key, value, actorID string) (*Setting, error) {
	if ownerKind != "provider" && ownerKind != "partner" {
		return nil, ErrInvalidInput
	}
	if ownerID == "" || !allowedSettingKeys[key] || len(key) > 200 || len(value) > 4000 {
		return nil, ErrInvalidInput
	}
	id, ver, err := s.store.CurrentVersion(ctx, ownerKind, ownerID, key)
	if err != nil {
		return nil, err
	}
	if id == "" {
		id, ver = platform.NewID(), 0
	}
	st := &Setting{
		ID: id, OwnerKind: ownerKind, OwnerID: ownerID, Key: key, Value: value,
		Version: ver + 1, UpdatedBy: actorID, UpdatedAt: nowRFC3339(),
	}
	if err := s.store.UpsertSetting(ctx, st); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Service) ListSettings(ctx context.Context, ownerKind, ownerID string) ([]Setting, error) {
	if ownerKind != "provider" && ownerKind != "partner" || ownerID == "" {
		return nil, ErrInvalidInput
	}
	return s.store.ListSettings(ctx, ownerKind, ownerID)
}

func (s *Service) SettingHistory(ctx context.Context, ownerKind, ownerID, key string) ([]Setting, error) {
	if ownerID == "" || !allowedSettingKeys[key] {
		return nil, ErrInvalidInput
	}
	return s.store.SettingHistory(ctx, ownerKind, ownerID, key)
}

// WHL-R03: reference creation validates supported kind and enforces tenant/kind/code uniqueness.
func (s *Service) CreateRef(ctx context.Context, providerID, kind, code, name, meta string) (*Ref, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if providerID == "" || !refKinds[kind] || code == "" || name == "" {
		return nil, ErrInvalidInput
	}
	r := &Ref{ID: platform.NewID(), Kind: kind, Code: code, Name: name,
		Meta: meta, Active: true, CreatedAt: nowRFC3339()}
	if err := s.store.CreateRef(ctx, providerID, r); err != nil {
		return nil, err
	}
	return r, nil
}

// WHL-R04: reference kinds are limited to the closed catalog.
func (s *Service) ListRefs(ctx context.Context, providerID, kind string) ([]Ref, error) {
	if kind != "" && !refKinds[kind] {
		return nil, ErrInvalidInput
	}
	return s.store.ListRefs(ctx, providerID, kind)
}

// WHL-R05: reference updates are tenant scoped and limited to name/active.
func (s *Service) UpdateRef(ctx context.Context, providerID, id string, name *string, active *bool) (*Ref, error) {
	return s.store.UpdateRef(ctx, providerID, id, name, active)
}

// WHL-R06: maintenance windows require RFC3339 start before end and start scheduled.
func (s *Service) CreateWindow(ctx context.Context, providerID, title, startsAt, endsAt string) (*MaintenanceWindow, error) {
	title = strings.TrimSpace(title)
	start, err1 := time.Parse(time.RFC3339, startsAt)
	end, err2 := time.Parse(time.RFC3339, endsAt)
	if providerID == "" || title == "" || err1 != nil || err2 != nil || !end.After(start) {
		return nil, ErrInvalidInput
	}
	w := &MaintenanceWindow{
		ID: platform.NewID(), ProviderID: providerID, Title: title,
		StartsAt: start.UTC().Format(time.RFC3339), EndsAt: end.UTC().Format(time.RFC3339),
		Status: "scheduled", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateWindow(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

func (s *Service) ListWindows(ctx context.Context, providerID string) ([]MaintenanceWindow, error) {
	return s.store.ListWindows(ctx, providerID)
}

// WHL-R07: closing a window is tenant scoped and preserves history.
func (s *Service) CloseWindow(ctx context.Context, providerID, id string) error {
	return s.store.CloseWindow(ctx, providerID, id)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
