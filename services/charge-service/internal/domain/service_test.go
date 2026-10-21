package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	payments  map[string]*Payment
	captures  map[string]*Capture
	byIdem    map[string]*Payment
	idemCap   map[string]*Capture
	statusSet map[string]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		payments: map[string]*Payment{}, captures: map[string]*Capture{},
		byIdem: map[string]*Payment{}, idemCap: map[string]*Capture{},
		statusSet: map[string]string{},
	}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreatePayment(ctx context.Context, p *Payment) error {
	f.payments[p.ID] = p
	if p.IdempotencyKey != "" {
		f.byIdem[p.ProviderID+":"+p.IdempotencyKey] = p
	}
	return nil
}
func (f *fakeStore) FindByIdempotencyKey(ctx context.Context, providerID, key string) (*Payment, *Capture, error) {
	if c, ok := f.idemCap[providerID+":"+key]; ok {
		return f.payments[c.PaymentID], c, nil
	}
	if p, ok := f.byIdem[providerID+":"+key]; ok {
		return p, nil, nil
	}
	return nil, nil, ErrNotFound
}
func (f *fakeStore) GetPayment(ctx context.Context, providerID, id string) (*Payment, error) {
	if p, ok := f.payments[id]; ok && p.ProviderID == providerID {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeStore) ListPayments(ctx context.Context, providerID, status string) ([]Payment, error) {
	return nil, nil
}
func (f *fakeStore) SetPaymentStatus(ctx context.Context, providerID, id, status, at string) error {
	if p, ok := f.payments[id]; ok && p.ProviderID == providerID {
		p.Status = status
		f.statusSet[id] = status
		return nil
	}
	return ErrNotFound
}
func (f *fakeStore) CreateCapture(ctx context.Context, providerID string, c *Capture, idemKey string) error {
	f.captures[c.ID] = c
	if idemKey != "" {
		f.idemCap[providerID+":"+idemKey] = c
	}
	return nil
}
func (f *fakeStore) ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error) {
	return nil, nil
}

func TestCreatePaymentValidation(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	cases := []struct {
		name    string
		method  string
		amount  int64
		wantErr error
	}{
		{"pix ok", "pix", 1000, nil},
		{"card ok", "card", 1, nil},
		{"boleto ok", "boleto", 999, nil},
		{"bad method", "crypto", 100, ErrInvalidInput},
		{"zero amount", "pix", 0, ErrInvalidInput},
		{"negative", "pix", -5, ErrInvalidInput},
	}
	for _, c := range cases {
		p, _, err := svc.CreatePayment(ctx, "prov", "", "", c.method, c.amount, "", "", "")
		if !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
		}
		if c.wantErr == nil && p == nil {
			t.Errorf("%s: nil payment", c.name)
		}
	}
}

func TestCreatePaymentDefaults(t *testing.T) {
	svc := NewService(newFakeStore())
	p, replayed, err := svc.CreatePayment(context.Background(), "prov", "", "", "PIX", 100, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if replayed {
		t.Error("new payment flagged as replay")
	}
	if p.Status != "authorized" {
		t.Errorf("status = %q, want authorized", p.Status)
	}
	if p.Currency != "BRL" {
		t.Errorf("currency = %q, want BRL", p.Currency)
	}
	if !p.Sandbox {
		t.Error("sandbox = false, want true")
	}
	if p.Method != "pix" {
		t.Errorf("method = %q, want normalized pix", p.Method)
	}
}

func TestCreatePaymentIdempotent(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p1, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 500, "", "", "key-1")
	p2, replayed, err := svc.CreatePayment(ctx, "prov", "", "", "pix", 500, "", "", "key-1")
	if err != nil || !replayed {
		t.Fatalf("replay err = %v replayed = %v", err, replayed)
	}
	if p1.ID != p2.ID {
		t.Error("idempotent replay created a different payment")
	}
}

func TestSetPaymentStatusTransitions(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 100, "", "", "")
	for _, st := range []string{"captured", "cancelled", "failed"} {
		if err := svc.SetPaymentStatus(ctx, "prov", p.ID, st); err != nil {
			t.Errorf("status %q: %v", st, err)
		}
	}
	for _, bad := range []string{"authorized", "pending", "bogus", ""} {
		if err := svc.SetPaymentStatus(ctx, "prov", p.ID, bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("status %q: err = %v, want ErrInvalidInput", bad, err)
		}
	}
	if err := svc.SetPaymentStatus(ctx, "other-tenant", p.ID, "captured"); !errors.Is(err, ErrNotFound) {
		t.Error("cross-tenant status change did not return not found")
	}
}

func TestCapturePayment(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p, c, replayed, err := svc.CapturePayment(ctx, "prov", "term-1", "", "", "pix", 200, "", "physical", "cap-1")
	if err != nil {
		t.Fatal(err)
	}
	if replayed || c.Channel != "physical" || c.TerminalID != "term-1" || c.PaymentID != p.ID {
		t.Errorf("bad capture: %+v", c)
	}
	// replay same idempotency key
	_, c2, rep2, err := svc.CapturePayment(ctx, "prov", "term-1", "", "", "pix", 200, "", "physical", "cap-1")
	if err != nil || !rep2 {
		t.Fatalf("replay err = %v replayed = %v", err, rep2)
	}
	if c2.ID != c.ID {
		t.Error("idempotent capture replay created a different capture")
	}
	// channel default + invalid
	_, c3, _, err := svc.CapturePayment(ctx, "prov", "", "", "", "pix", 100, "", "", "")
	if err != nil || c3.Channel != "digital" {
		t.Errorf("default channel = %q err = %v, want digital", c3.Channel, err)
	}
	if _, _, _, err := svc.CapturePayment(ctx, "prov", "", "", "", "pix", 100, "", "carrier-pigeon", ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("invalid channel accepted")
	}
}
