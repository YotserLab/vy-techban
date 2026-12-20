package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct{ debits []RecurringDebit }

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreateRecurringDebit(ctx context.Context, providerID string, d *RecurringDebit) error {
	f.debits = append(f.debits, *d)
	return nil
}
func (f *fakeStore) ListRecurringDebits(ctx context.Context, providerID, personID string) ([]RecurringDebit, error) {
	return f.debits, nil
}

// PAY-R10
func TestRecurringDebitRules(t *testing.T) {
	svc := NewService(&fakeStore{})
	ctx := context.Background()
	d, err := svc.CreateRecurringDebit(ctx, "prov", "per-1", "", 500, 15)
	if err != nil || d.Status != "active" {
		t.Fatalf("debit: %v %+v", err, d)
	}
	for _, c := range []struct {
		name   string
		person string
		amount int64
		day    int
	}{
		{"empty person", "", 100, 1},
		{"zero amount", "p", 0, 1},
		{"day 0", "p", 100, 0},
		{"day 29", "p", 100, 29},
		{"day -1", "p", 100, -1},
	} {
		if _, err := svc.CreateRecurringDebit(ctx, "prov", c.person, "", c.amount, c.day); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: accepted", c.name)
		}
	}
	// day 28 is the boundary — must pass
	if _, err := svc.CreateRecurringDebit(ctx, "prov", "p", "", 100, 28); err != nil {
		t.Error("day 28 rejected")
	}
}
