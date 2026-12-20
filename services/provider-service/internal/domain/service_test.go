package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	providers map[string]*Provider
	partners  map[string]*Partner
}

func newFakeStore() *fakeStore {
	return &fakeStore{providers: map[string]*Provider{}, partners: map[string]*Partner{}}
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateProvider(_ context.Context, p *Provider) error {
	for _, existing := range f.providers {
		if existing.Slug == p.Slug {
			return ErrConflict
		}
	}
	cp := *p
	f.providers[p.ID] = &cp
	return nil
}

func (f *fakeStore) GetProviderBySlug(_ context.Context, slug string) (*Provider, error) {
	for _, p := range f.providers {
		if p.Slug == slug {
			return p, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeStore) ListProviders(context.Context) ([]Provider, error) {
	out := make([]Provider, 0, len(f.providers))
	for _, p := range f.providers {
		out = append(out, *p)
	}
	return out, nil
}

func (f *fakeStore) CreatePartner(_ context.Context, p *Partner) error {
	for _, existing := range f.partners {
		if existing.ProviderID == p.ProviderID && existing.Slug == p.Slug {
			return ErrConflict
		}
	}
	cp := *p
	f.partners[p.ID] = &cp
	return nil
}

func (f *fakeStore) ListPartners(_ context.Context, providerID string) ([]Partner, error) {
	var out []Partner
	for _, p := range f.partners {
		if p.ProviderID == providerID {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (f *fakeStore) SetPartnerStatus(_ context.Context, providerID, id, status string) error {
	p, ok := f.partners[id]
	if !ok || p.ProviderID != providerID {
		return ErrNotFound
	}
	p.Status = status
	return nil
}

func TestProviderCreationNormalizesSlug(t *testing.T) {
	svc := NewService(newFakeStore())
	p, err := svc.CreateProvider(context.Background(), "  TechBanPay  ", "TechBan")
	if err != nil {
		t.Fatal(err)
	}
	// TEN-R01: provider slugs are lowercase, trimmed, active and unique.
	if p.Slug != "techbanpay" || p.Status != "active" {
		t.Fatalf("unexpected provider: %+v", p)
	}
	if _, err := svc.CreateProvider(context.Background(), "TECHBANPAY", "Other"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug: want ErrConflict, got %v", err)
	}
}

func TestProviderBySlugNormalizesLookup(t *testing.T) {
	svc := NewService(newFakeStore())
	if _, err := svc.CreateProvider(context.Background(), "techban", "TechBan"); err != nil {
		t.Fatal(err)
	}
	// TEN-R02: lookup uses the same canonical tenant key as creation.
	p, err := svc.ProviderBySlug(context.Background(), "TECHBAN")
	if err != nil || p.Slug != "techban" {
		t.Fatalf("lookup: p=%+v err=%v", p, err)
	}
}

func TestPartnerLifecycleValidation(t *testing.T) {
	svc := NewService(newFakeStore())
	partner, err := svc.CreatePartner(context.Background(), "prv1", " WhiteLabel ", "White Label")
	if err != nil {
		t.Fatal(err)
	}
	// TEN-R03: partner slugs are canonical and start active inside the provider.
	if partner.Slug != "whitelabel" || partner.Status != "active" {
		t.Fatalf("unexpected partner: %+v", partner)
	}
	if _, err := svc.CreatePartner(context.Background(), "prv1", "WHITELABEL", "Other"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate partner slug: want ErrConflict, got %v", err)
	}
	// TEN-R04: only the documented lifecycle values are accepted.
	if err := svc.SetPartnerStatus(context.Background(), "prv1", partner.ID, "suspended"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPartnerStatus(context.Background(), "prv1", partner.ID, "deleted"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("bad status: want ErrInvalidTransition, got %v", err)
	}
}
