package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	contracts map[string]*Contract
	cancelErr error
	createErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{contracts: map[string]*Contract{}}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreateContract(ctx context.Context, c *Contract) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.contracts[c.ID] = c
	return nil
}
func (f *fakeStore) ListContracts(ctx context.Context, providerID, kind string) ([]Contract, error) {
	return nil, nil
}
func (f *fakeStore) CancelContract(ctx context.Context, providerID, id string) error {
	if f.cancelErr != nil {
		return f.cancelErr
	}
	c, ok := f.contracts[id]
	if !ok || c.ProviderID != providerID {
		return ErrNotFound
	}
	if c.Status != "quoted" && c.Status != "active" {
		return ErrInvalidTransition
	}
	c.Status = "cancelled"
	return nil
}

type fakePersons struct{ exists bool }

func (f fakePersons) PersonExists(ctx context.Context, providerID, personID string) (bool, error) {
	return f.exists, nil
}

// PRD-R01, PRD-R02, PRD-R03
func TestQuoteDeterministic(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{})
	ctx := context.Background()
	fees := map[string]int64{"insurance": 350, "capitalization": 150, "credit": 500}
	for kind, fee := range fees {
		q, err := svc.QuoteProduct(ctx, kind, "per-1", 10000)
		if err != nil {
			t.Fatal(err)
		}
		if q.FeeBps != fee || q.PremiumCents != 10000*fee/10000 {
			t.Errorf("%s: quote = %+v", kind, q)
		}
		if !q.Sandbox || q.Currency != "BRL" {
			t.Errorf("%s: not marked sandbox/BRL", kind)
		}
	}
	// determinism: same input → same reference
	q1, _ := svc.QuoteProduct(ctx, "insurance", "per-1", 5000)
	q2, _ := svc.QuoteProduct(ctx, "insurance", "per-1", 5000)
	if q1.Reference != q2.Reference {
		t.Error("quotes not deterministic")
	}
	if _, err := svc.QuoteProduct(ctx, "lottery", "per-1", 100); !errors.Is(err, ErrInvalidInput) {
		t.Error("unknown kind quoted")
	}
	if _, err := svc.QuoteProduct(ctx, "credit", "per-1", 0); !errors.Is(err, ErrInvalidInput) {
		t.Error("zero amount quoted")
	}
}

// PRD-R05, PRD-R06
func TestCreateContract(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{exists: true})
	ctx := context.Background()
	c, err := svc.CreateContract(ctx, "prov", "insurance", "per-1", "", nil)
	if err != nil || c.Status != "quoted" {
		t.Fatalf("contract: %v %+v", err, c)
	}
	if _, err := svc.CreateContract(ctx, "prov", "lottery", "", "", nil); !errors.Is(err, ErrInvalidInput) {
		t.Error("bad kind accepted")
	}
	neg := int64(-5)
	if _, err := svc.CreateContract(ctx, "prov", "credit", "", "", &neg); !errors.Is(err, ErrInvalidInput) {
		t.Error("negative premium accepted")
	}
	// unknown person rejected
	if _, err := NewService(newFakeStore(), fakePersons{exists: false}).
		CreateContract(ctx, "prov", "credit", "ghost", "", nil); !errors.Is(err, ErrNotFound) {
		t.Error("contract on unknown person accepted")
	}
}

// PRD-R04
func TestIssueContractReference(t *testing.T) {
	svc := NewService(newFakeStore(), fakePersons{})
	q, err := svc.QuoteProduct(context.Background(), "credit", "per-1", 10000)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := svc.IssueContract(context.Background(), *q)
	if err != nil || ref == "" {
		t.Fatalf("issue ref = %q err = %v", ref, err)
	}
	if again, _ := svc.IssueContract(context.Background(), *q); again != ref {
		t.Error("issue reference is not deterministic")
	}
	if _, err := svc.IssueContract(context.Background(), Quote{Kind: "credit"}); !errors.Is(err, ErrInvalidInput) {
		t.Error("empty quote accepted for issue")
	}
}

// PRD-R07
func TestCancelContractTransitions(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, fakePersons{exists: true})
	ctx := context.Background()
	c, err := svc.CreateContract(ctx, "prov", "insurance", "per-1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CancelContract(ctx, "prov", c.ID); err != nil {
		t.Fatalf("cancel quoted: %v", err)
	}
	if err := svc.CancelContract(ctx, "prov", c.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("second cancel: err = %v, want ErrInvalidTransition", err)
	}
	if err := svc.CancelContract(ctx, "other", c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant cancelled contract: err = %v, want ErrNotFound", err)
	}
}

// PRD-R05
func TestContractBuilderRejectsInvalidAggregate(t *testing.T) {
	if _, err := NewContractBuilder("", "credit").Build(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("empty provider: err = %v, want ErrInvalidInput", err)
	}
	if _, err := NewContractBuilder("prov", "lottery").Build(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("unknown kind: err = %v, want ErrInvalidInput", err)
	}
	neg := int64(-1)
	if _, err := NewContractBuilder("prov", "credit").WithPremiumCents(&neg).Build(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("negative premium: err = %v, want ErrInvalidInput", err)
	}
	c, err := NewContractBuilder("prov", "credit").WithPerson("per-1").Build()
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != "quoted" || c.PersonID != "per-1" || c.ID == "" {
		t.Errorf("built contract = %+v", c)
	}
}

// PRD-R02
func TestStaticProductFeeStrategyTable(t *testing.T) {
	strategy := NewStaticProductFeeStrategy(kindFeeBps)
	for kind, want := range map[string]int64{"insurance": 350, "capitalization": 150, "credit": 500} {
		got, ok := strategy.FeeBps(kind, 10000)
		if !ok || got != want {
			t.Errorf("%s fee = %d/%v, want %d/true", kind, got, ok, want)
		}
	}
	if _, ok := strategy.FeeBps("lottery", 10000); ok {
		t.Error("unknown product kind resolved a fee")
	}
}

func TestIssueContractHandlesShortKindWithoutPanic(t *testing.T) {
	svc := NewService(nil, nil)
	if _, err := svc.IssueContract(context.Background(), Quote{Kind: "x", AmountCents: 100, Reference: "ref"}); err != nil {
		t.Fatalf("short kind should not panic or fail before deterministic reference: %v", err)
	}
}
