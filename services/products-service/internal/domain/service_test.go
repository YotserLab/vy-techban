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
	return f.cancelErr
}

type fakePersons struct{ exists bool }

func (f fakePersons) PersonExists(ctx context.Context, providerID, personID string) (bool, error) {
	return f.exists, nil
}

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
