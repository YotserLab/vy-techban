package domain

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	links      map[string]*PaymentLink
	byToken    map[string]*PaymentLink
	consumed   map[string]bool // linkID+paymentID consumed
	consumeErr error
	usesByID   map[string]int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		links: map[string]*PaymentLink{}, byToken: map[string]*PaymentLink{},
		consumed: map[string]bool{}, usesByID: map[string]int64{},
	}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreateLink(ctx context.Context, l *PaymentLink) error {
	f.links[l.ID] = l
	f.byToken[l.Token] = l
	return nil
}
func (f *fakeStore) ListLinks(ctx context.Context, providerID string) ([]PaymentLink, error) {
	return nil, nil
}
func (f *fakeStore) ResolveLink(ctx context.Context, token, now string) (*PaymentLink, error) {
	l, ok := f.byToken[token]
	if !ok {
		return nil, ErrNotFound
	}
	if l.ExpiresAt != "" && l.ExpiresAt <= now {
		return nil, ErrNotFound
	}
	if !l.Active || (l.MaxUses != nil && f.usesByID[l.ID] >= *l.MaxUses) {
		return nil, ErrInvalidInput
	}
	return l, nil
}
func (f *fakeStore) RevokeLink(ctx context.Context, providerID, id string) error {
	if l, ok := f.links[id]; ok {
		l.Active = false
		return nil
	}
	return ErrNotFound
}
func (f *fakeStore) ConsumeUse(ctx context.Context, providerID, linkID, paymentID, chargeID, at string) error {
	if f.consumeErr != nil {
		return f.consumeErr
	}
	l := f.links[linkID]
	if l == nil || !l.Active || (l.MaxUses != nil && f.usesByID[linkID] >= *l.MaxUses) {
		return ErrInvalidInput
	}
	f.usesByID[linkID]++
	f.consumed[linkID+paymentID] = true
	return nil
}
func (f *fakeStore) ChargeExists(ctx context.Context, linkID, paymentID string) (bool, error) {
	return f.consumed[linkID+paymentID], nil
}
func (f *fakeStore) ListChargePaymentIDs(ctx context.Context, providerID, linkID string) ([]string, error) {
	return nil, nil
}

type fakePayments struct {
	pay   PaymentResult
	err   error
	calls int
}

func (f *fakePayments) CreatePayment(ctx context.Context, req PaymentRequest) (PaymentResult, error) {
	f.calls++
	if f.err != nil {
		return PaymentResult{}, f.err
	}
	p := f.pay
	if p.ID == "" {
		p.ID = "pay-1"
	}
	return p, nil
}

// PAY-R06
func TestCreateLinkValidation(t *testing.T) {
	svc := NewService(newFakeStore(), &fakePayments{})
	ctx := context.Background()
	future := time.Now().Add(time.Hour).Format(time.RFC3339)
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)

	if _, err := svc.CreateLink(ctx, "prov", "", "static", 100, "", "", nil, future); err != nil {
		t.Errorf("valid static link: %v", err)
	}
	for _, c := range []struct {
		name    string
		kind    string
		amount  int64
		maxUses *int64
		expires string
	}{
		{"bad kind", "dynamic", 100, nil, ""},
		{"zero amount", "static", 0, nil, ""},
		{"negative maxUses", "static", 1, i64p(-1), ""},
		{"zero maxUses", "static", 1, i64p(0), ""},
		{"past expiry", "static", 1, nil, past},
		{"bad expiry format", "static", 1, nil, "tomorrow"},
	} {
		if _, err := svc.CreateLink(ctx, "prov", "", c.kind, c.amount, "", "", c.maxUses, c.expires); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: err = %v, want ErrInvalidInput", c.name, err)
		}
	}
}

// PAY-R07, PAY-R08
func TestPayByLinkFlow(t *testing.T) {
	store := newFakeStore()
	pay := &fakePayments{pay: PaymentResult{ID: "pay-1"}}
	svc := NewService(store, pay)
	ctx := context.Background()
	one := int64(1)
	l, _ := svc.CreateLink(ctx, "prov", "", "static", 500, "", "", &one, "")

	got, p, err := svc.PayByLink(ctx, l.Token, "", "pix", "", "")
	if err != nil || p.ID != "pay-1" || got.ID != l.ID {
		t.Fatalf("pay by link: %v %v %v", got, p, err)
	}
	if pay.calls != 1 {
		t.Fatalf("payment calls = %d, want 1", pay.calls)
	}
	// exhausted: maxUses=1 consumed → next pay rejects
	if _, _, err := svc.PayByLink(ctx, l.Token, "", "pix", "", ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("exhausted link: err = %v, want ErrInvalidInput", err)
	}
	// unknown + revoked
	if _, _, err := svc.PayByLink(ctx, "bogus", "", "pix", "", ""); !errors.Is(err, ErrNotFound) {
		t.Error("unknown token did not 404")
	}
	l2, _ := svc.CreateLink(ctx, "prov", "", "static", 100, "", "", nil, "")
	_ = svc.RevokeLink(ctx, "prov", l2.ID)
	if _, _, err := svc.PayByLink(ctx, l2.Token, "", "pix", "", ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("revoked link did not return invalid input")
	}
}

// PAY-R09
func TestPayByLinkReplayDoesNotConsume(t *testing.T) {
	store := newFakeStore()
	pay := &fakePayments{pay: PaymentResult{ID: "pay-1", Replayed: true}}
	svc := NewService(store, pay)
	ctx := context.Background()
	l, _ := svc.CreateLink(ctx, "prov", "", "static", 500, "", "", nil, "")
	store.consumed[l.ID+"pay-1"] = true // charge binding already exists

	if _, _, err := svc.PayByLink(ctx, l.Token, "", "pix", "", "idem-1"); err != nil {
		t.Fatal(err)
	}
	if store.usesByID[l.ID] != 0 {
		t.Error("replayed payment consumed a use")
	}
}

func i64p(v int64) *int64 { return &v }
