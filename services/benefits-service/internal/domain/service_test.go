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
	offers     map[string]*Offer
	entriesErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		accounts: map[string]bool{}, plans: map[string]bool{}, offers: map[string]*Offer{},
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
	key := providerID + ":" + o.PartnerName + ":" + o.Title
	if existing, ok := f.offers[key]; ok {
		existing.Category = o.Category
		existing.PointsCost = o.PointsCost
		existing.PriceCents = o.PriceCents
		existing.Available = o.Available
		return nil
	}
	cp := *o
	f.offers[key] = &cp
	return nil
}
func (f *fakeStore) ListOffers(ctx context.Context, providerID string) ([]Offer, error) {
	return nil, nil
}
func (f *fakeStore) OfferExists(ctx context.Context, providerID, offerID string) (bool, error) {
	for key, offer := range f.offers {
		if key[:len(providerID)] == providerID && offer.ID == offerID {
			return true, nil
		}
	}
	return false, nil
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

// BEN-R02: direction is closed and points must be positive.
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

// BEN-R01: first balance read provisions a zero-balance account.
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

// BEN-R03: plan names are required/unique and monthly amounts cannot be negative.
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

// BEN-R05/BEN-R06: consent is rejected unless offer and person exist in the tenant.
func TestConsentCrossChecks(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, fakePersons{exists: true})
	ctx := context.Background()
	offer, err := svc.UpsertOffer(ctx, "prov", "par", "Lanche", "food", nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}

	// unknown offer
	if _, err := svc.CreateConsent(ctx, "prov", "nope", "per-1", "app", true); !errors.Is(err, ErrNotFound) {
		t.Error("consent on unknown offer accepted")
	}
	// ok
	if _, err := svc.CreateConsent(ctx, "prov", offer.ID, "per-1", "app", true); err != nil {
		t.Fatalf("valid consent: %v", err)
	}
	// unknown person
	svc2 := NewService(store, fakePersons{exists: false})
	if _, err := svc2.CreateConsent(ctx, "prov", offer.ID, "ghost", "app", true); !errors.Is(err, ErrNotFound) {
		t.Error("consent on unknown person accepted")
	}
}

func TestOfferUpsertIdempotencyKey(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, fakePersons{})
	ctx := context.Background()
	// BEN-R04: provider + partner name + title identifies the catalog row across retries.
	if _, err := svc.UpsertOffer(ctx, "prov", "par", "Lanche", "food", nil, nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpsertOffer(ctx, "prov", "par", "Lanche", "snack", nil, nil, false); err != nil {
		t.Fatal(err)
	}
	if len(store.offers) != 1 {
		t.Fatalf("upsert created %d rows, want 1", len(store.offers))
	}
	stored := store.offers["prov:par:Lanche"]
	if stored.Category != "snack" || stored.Available {
		t.Fatalf("upsert did not update existing row: %+v", stored)
	}
	if _, err := svc.UpsertOffer(ctx, "prov", "par", "Lanche", "", nil, nil, true); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing category: %v", err)
	}
}
