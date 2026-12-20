package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	accounts  map[string]*Account
	entries   map[string]*LedgerEntry
	scheduled map[string]*ScheduledPayment
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		accounts:  map[string]*Account{},
		entries:   map[string]*LedgerEntry{},
		scheduled: map[string]*ScheduledPayment{},
	}
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateAccount(_ context.Context, a *Account) error {
	cp := *a
	f.accounts[a.ID] = &cp
	return nil
}

func (f *fakeStore) ListAccounts(_ context.Context, providerID string) ([]Account, error) {
	var out []Account
	for _, a := range f.accounts {
		if a.ProviderID == providerID {
			out = append(out, *a)
		}
	}
	return out, nil
}

func (f *fakeStore) Balance(_ context.Context, accountID string) (int64, error) {
	var bal int64
	for _, e := range f.entries {
		if e.AccountID != accountID {
			continue
		}
		if e.Direction == "credit" {
			bal += e.AmountCents
		} else {
			bal -= e.AmountCents
		}
	}
	return bal, nil
}

func (f *fakeStore) PostEntry(_ context.Context, providerID string, e *LedgerEntry) error {
	a, ok := f.accounts[e.AccountID]
	if !ok || a.ProviderID != providerID {
		return ErrNotFound
	}
	if e.PaymentID != "" {
		for _, existing := range f.entries {
			if existing.PaymentID == e.PaymentID {
				*e = *existing
				return nil
			}
		}
	}
	if e.Direction == "debit" {
		bal, _ := f.Balance(context.Background(), e.AccountID)
		if bal < e.AmountCents {
			return ErrInsufficientBalance
		}
	}
	cp := *e
	f.entries[e.ID] = &cp
	return nil
}

func (f *fakeStore) ListEntries(_ context.Context, providerID, accountID string) ([]LedgerEntry, error) {
	var out []LedgerEntry
	for _, e := range f.entries {
		if e.AccountID == accountID && f.accounts[accountID].ProviderID == providerID {
			out = append(out, *e)
		}
	}
	return out, nil
}

func (f *fakeStore) AccountOwner(_ context.Context, accountID string) (string, error) {
	if a, ok := f.accounts[accountID]; ok {
		return a.ProviderID, nil
	}
	return "", ErrNotFound
}

func (f *fakeStore) CreateScheduledPayment(_ context.Context, providerID string, sp *ScheduledPayment, createdBy string) error {
	cp := *sp
	f.scheduled[sp.ID] = &cp
	return nil
}

func (f *fakeStore) ListScheduledPayments(_ context.Context, providerID string) ([]ScheduledPayment, error) {
	var out []ScheduledPayment
	for _, sp := range f.scheduled {
		out = append(out, *sp)
	}
	return out, nil
}

// WAL-R01
func TestCreateAccountDefaults(t *testing.T) {
	svc := NewService(newFakeStore())
	a, err := svc.CreateAccount(context.Background(), "prov", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != "settlement" || a.Currency != "BRL" {
		t.Errorf("defaults = %s/%s, want settlement/BRL", a.Kind, a.Currency)
	}
	if _, err := svc.CreateAccount(context.Background(), "", "", "", "", ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("empty provider accepted")
	}
}

// WAL-R02, WAL-R05
func TestBalanceTenantIsolationAndDerivedBalance(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	a, _ := svc.CreateAccount(ctx, "prov", "", "", "", "")
	if _, err := svc.PostEntry(ctx, "prov", a.ID, "credit", 1000, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PostEntry(ctx, "prov", a.ID, "debit", 250, "", ""); err != nil {
		t.Fatal(err)
	}
	bal, err := svc.Balance(ctx, "prov", a.ID)
	if err != nil || bal != 750 {
		t.Errorf("balance = %d err = %v, want 750", bal, err)
	}
	if _, err := svc.Balance(ctx, "other", a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant balance: err = %v, want ErrNotFound", err)
	}
}

// WAL-R03, WAL-R04
func TestPostEntryValidationAndInsufficientBalance(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	a, _ := svc.CreateAccount(ctx, "prov", "", "", "", "")
	for _, tc := range []struct {
		direction string
		amount    int64
	}{
		{"", 100}, {"transfer", 100}, {"credit", 0}, {"debit", -1},
	} {
		if _, err := svc.PostEntry(ctx, "prov", a.ID, tc.direction, tc.amount, "", ""); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s/%d accepted", tc.direction, tc.amount)
		}
	}
	if _, err := svc.PostEntry(ctx, "prov", a.ID, "debit", 100, "", ""); !errors.Is(err, ErrInsufficientBalance) {
		t.Errorf("debit without balance: err = %v, want ErrInsufficientBalance", err)
	}
	if len(store.entries) != 0 {
		t.Error("rejected debit created a ledger entry")
	}
}

// WAL-R05, WAL-R06
func TestLedgerPaymentIDReplayDoesNotDoublePost(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	a, _ := svc.CreateAccount(ctx, "prov", "", "", "", "")
	first, err := svc.PostEntry(ctx, "prov", a.ID, "credit", 1000, "settlement", "pay-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.PostEntry(ctx, "prov", a.ID, "credit", 1000, "settlement", "pay-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Error("payment_id replay produced a distinct entry")
	}
	if len(store.entries) != 1 {
		t.Errorf("entries = %d, want 1", len(store.entries))
	}
	bal, _ := svc.Balance(ctx, "prov", a.ID)
	if bal != 1000 {
		t.Errorf("balance = %d, want exactly one 1000 credit", bal)
	}
}

// WAL-R07, WAL-R08
func TestScheduledPaymentRules(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	a, _ := svc.CreateAccount(ctx, "prov", "", "", "", "")
	sp, err := svc.CreateScheduledPayment(ctx, "prov", a.ID, "Fornecedor", 500, "2026-01-02T00:00:00Z", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Status != "scheduled" {
		t.Errorf("status = %q, want scheduled", sp.Status)
	}
	for _, tc := range []struct {
		beneficiary string
		amount      int64
		when        string
	}{
		{"", 100, "2026-01-02T00:00:00Z"}, {"x", 0, "2026-01-02T00:00:00Z"}, {"x", 100, ""},
	} {
		if _, err := svc.CreateScheduledPayment(ctx, "prov", a.ID, tc.beneficiary, tc.amount, tc.when, "u"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v accepted", tc)
		}
	}
	if _, err := svc.CreateScheduledPayment(ctx, "other", a.ID, "x", 100, "2026-01-02T00:00:00Z", "u"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant schedule: err = %v, want ErrNotFound", err)
	}
}
