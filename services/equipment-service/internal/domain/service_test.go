package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	assets    map[string]*Asset
	terminals map[string]*Terminal
}

func newFakeStore() *fakeStore {
	return &fakeStore{assets: map[string]*Asset{}, terminals: map[string]*Terminal{}}
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateAsset(_ context.Context, a *Asset) error {
	for _, e := range f.assets {
		if e.ProviderID == a.ProviderID && e.Serial == a.Serial {
			return ErrConflict
		}
	}
	cp := *a
	f.assets[a.ID] = &cp
	return nil
}

func (f *fakeStore) ListAssets(_ context.Context, providerID, status string) ([]Asset, error) {
	var out []Asset
	for _, a := range f.assets {
		if a.ProviderID == providerID && (status == "" || a.Status == status) {
			out = append(out, *a)
		}
	}
	return out, nil
}

func (f *fakeStore) SetAssetStatus(_ context.Context, providerID, id, status, assignedTo, at string) error {
	a, ok := f.assets[id]
	if !ok || a.ProviderID != providerID {
		return ErrNotFound
	}
	a.Status, a.UpdatedAt = status, at
	if assignedTo != "" {
		a.AssignedTo = assignedTo
	}
	return nil
}

func (f *fakeStore) CreateTerminal(_ context.Context, t *Terminal) error {
	for _, e := range f.terminals {
		if e.ProviderID == t.ProviderID && e.Label == t.Label {
			return ErrConflict
		}
	}
	cp := *t
	f.terminals[t.ID] = &cp
	return nil
}

func (f *fakeStore) ListTerminals(_ context.Context, providerID string) ([]Terminal, error) {
	var out []Terminal
	for _, t := range f.terminals {
		if t.ProviderID == providerID {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (f *fakeStore) GetTerminal(_ context.Context, providerID, id string) (*Terminal, error) {
	t, ok := f.terminals[id]
	if !ok || t.ProviderID != providerID {
		return nil, ErrNotFound
	}
	return t, nil
}

// EQP-R01/EQP-R02: assets start in stock, reject duplicate serials and enforce the closed lifecycle.
func TestAssetLifecycle(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	a, err := s.CreateAsset(ctx, "prv1", "", "pos", "SN-001", "PAX A920")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "stock" {
		t.Fatalf("want stock, got %s", a.Status)
	}
	if _, err := s.CreateAsset(ctx, "prv1", "", "pos", "SN-001", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("dup serial: want ErrConflict, got %v", err)
	}
	if err := s.SetAssetStatus(ctx, "prv1", a.ID, "assigned", "user-9"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssetStatus(ctx, "prv1", a.ID, "bogus", ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad status: want ErrInvalidInput, got %v", err)
	}
	if err := s.SetAssetStatus(ctx, "prv1", "nope", "active", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
}

// EQP-R03/EQP-R04: terminals start registered with validated/defaulted capabilities and unique labels.
func TestTerminalValidation(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	term, err := s.CreateTerminal(ctx, "prv1", "", "", "Caixa 1", []string{"card", "pix"})
	if err != nil {
		t.Fatal(err)
	}
	if term.Capabilities != "card,pix" || term.Status != "registered" {
		t.Fatalf("unexpected terminal: %+v", term)
	}
	// Empty capabilities default to card.
	t2, err := s.CreateTerminal(ctx, "prv1", "", "", "Caixa 2", nil)
	if err != nil || t2.Capabilities != "card" {
		t.Fatalf("default caps: %v %+v", err, t2)
	}
	if _, err := s.CreateTerminal(ctx, "prv1", "", "", "Caixa 3", []string{"nfc"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad capability: want ErrInvalidInput, got %v", err)
	}
	if _, err := s.CreateTerminal(ctx, "prv1", "", "", "Caixa 1", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("dup label: want ErrConflict, got %v", err)
	}
}

func TestTerminalReadIsTenantScoped(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()
	term, err := s.CreateTerminal(ctx, "prv1", "", "", "Caixa 1", nil)
	if err != nil {
		t.Fatal(err)
	}
	// EQP-R05: a terminal existing in another tenant is not found.
	if _, err := s.GetTerminal(ctx, "prv2", term.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant terminal read: want ErrNotFound, got %v", err)
	}
	if got, err := s.GetTerminal(ctx, "prv1", term.ID); err != nil || got.ID != term.ID {
		t.Fatalf("same-tenant read: got=%+v err=%v", got, err)
	}
}
