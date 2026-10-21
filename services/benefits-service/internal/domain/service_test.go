package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	balance    int64
	accounts   map[string]bool
	plans      map[string]bool
	offers     map[string]bool
	entriesErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		accounts: map[string]bool{}, plans: map[string]bool{}, offers: map[string]bool{},
	}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) PointsAccount(ctx context.Context, providerID, personID, id, at string) (string, int64, error) {
	acc := "acc-" + personID
	f.accounts[acc] = true
	return acc, f.balance, nil
}
func (f *fakeStore) PostPointsEntry(ctx context.Context, providerID string, e *PointsEntry) error {
	return f.entriesErr
}
func (f *fakeStore) CreatePlan(ctx context.Context, providerID string, p *Plan) error {
	if f.plans[p.Name] {
		return ErrConflict
	}
	f.plans[p.Name] = true
	return nil
}
func (f *fakeStore) ListPlans(ctx context.Context, providerID string) ([]Plan, error) {
	return nil, nil
}
func (f *fakeStore) UpsertOffer(ctx context.Context, providerID string, o *Offer) error {
	f.offers[o.PartnerName+":"+o.Title] = true
	return nil
}
func (f *fakeStore) ListOffers(ctx context.Context, providerID string) ([]Offer, error) {
	return nil, nil
}
func (f *fakeStore) OfferExists(ctx context.Context, providerID, offerID string) (bool, error) {
	return f.offers[offerID], nil
}
func (f *fakeStore) CreateConsent(ctx context.Context, providerID string, c *OfferConsent) error {
	return nil
}
func (f *fakeStore) ListConsents(ctx context.Context, providerID, offerID string) ([]OfferConsent, error) {
	return nil, nil
}

type fakePersons struct{ exists bool }

func (f fakePersons) PersonExists(ctx context.Context, providerID, personID string) (bool, error) {
	return f.exists, nil
}

func TestPointsEntryValidation(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{})
	ctx := context.Background()
	for _, dir := range []string{"earn", "redeem", "expire"} {
		if _, err := svc.PostPointsEntry(ctx, "prov", "acc-1", dir, 10, ""); err != nil {
			t.Errorf("direction %q: %v", dir, err)
		}
	}
	if _, err := svc.PostPointsEntry(ctx, "prov", "acc-1", "spend", 10, ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("bad direction accepted")
	}
	if _, err := svc.PostPointsEntry(ctx, "prov", "acc-1", "earn", 0, ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("zero points accepted")
	}
}

func TestPointsAccountAutoProvision(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{})
	accID, bal, err := svc.PointsBalance(context.Background(), "prov", "per-1")
	if err != nil || accID == "" {
		t.Fatalf("auto-provision: %v %q", err, accID)
	}
	if bal != 0 {
		t.Errorf("new account balance = %d, want 0", bal)
	}
}

func TestPlanValidation(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{})
	ctx := context.Background()
	if _, err := svc.CreatePlan(ctx, "prov", "Basic", "", 990); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePlan(ctx, "prov", "Basic", "", 100); !errors.Is(err, ErrConflict) {
		t.Error("duplicate plan name accepted")
	}
	if _, err := svc.CreatePlan(ctx, "prov", "", "", 100); !errors.Is(err, ErrInvalidInput) {
		t.Error("empty name accepted")
	}
	if _, err := svc.CreatePlan(ctx, "prov", "X", "", -1); !errors.Is(err, ErrInvalidInput) {
		t.Error("negative price accepted")
	}
}

func TestConsentCrossChecks(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, fakePersons{exists: true})
	ctx := context.Background()
	store.offers["par:Lanche"] = true

	// unknown offer
	if _, err := svc.CreateConsent(ctx, "prov", "nope", "per-1", "app", true); !errors.Is(err, ErrNotFound) {
		t.Error("consent on unknown offer accepted")
	}
	// ok
	if _, err := svc.CreateConsent(ctx, "prov", "par:Lanche", "per-1", "app", true); err != nil {
		t.Fatalf("valid consent: %v", err)
	}
	// unknown person
	svc2 := NewService(store, fakePersons{exists: false})
	if _, err := svc2.CreateConsent(ctx, "prov", "par:Lanche", "ghost", "app", true); !errors.Is(err, ErrNotFound) {
		t.Error("consent on unknown person accepted")
	}
}
