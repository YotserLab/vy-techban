package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	recs      map[string]*Receivable
	order     []string
	statuses  map[string]string
	anticips  []AnticipationRequest
	reports   []ReconciliationReport
	runs      []SettlementRun
	claimFail bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{recs: map[string]*Receivable{}, statuses: map[string]string{}}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreateReceivable(ctx context.Context, r *Receivable) error {
	f.recs[r.ID] = r
	f.order = append(f.order, r.ID)
	f.statuses[r.ID] = r.Status
	return nil
}
func (f *fakeStore) ListReceivables(ctx context.Context, providerID, status string) ([]Receivable, error) {
	return nil, nil
}
func (f *fakeStore) DueReceivables(ctx context.Context, providerID, upTo string) ([]Receivable, error) {
	var out []Receivable
	for _, id := range f.order {
		r := f.recs[id]
		if r.ProviderID == providerID && f.statuses[id] == "scheduled" && r.DueDate <= upTo {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *fakeStore) ClaimReceivable(ctx context.Context, id string) (bool, error) {
	if f.claimFail {
		return false, nil
	}
	if f.statuses[id] != "scheduled" {
		return false, nil
	}
	f.statuses[id] = "settling"
	return true, nil
}
func (f *fakeStore) SettleReceivable(ctx context.Context, providerID, id string) error {
	if f.statuses[id] != "settling" {
		return ErrInvalidTransition
	}
	f.statuses[id] = "settled"
	return nil
}
func (f *fakeStore) UnclaimReceivable(ctx context.Context, id string) error {
	if f.statuses[id] == "settling" {
		f.statuses[id] = "scheduled"
	}
	return nil
}
func (f *fakeStore) InsertRun(ctx context.Context, run *SettlementRun, actorID string) error {
	f.runs = append(f.runs, *run)
	return nil
}
func (f *fakeStore) ListRuns(ctx context.Context, providerID string) ([]SettlementRun, error) {
	return f.runs, nil
}
func (f *fakeStore) ReceivableStatus(ctx context.Context, providerID, id string) (string, error) {
	if s, ok := f.statuses[id]; ok {
		return s, nil
	}
	return "", ErrNotFound
}
func (f *fakeStore) InsertAnticipation(ctx context.Context, a *AnticipationRequest) error {
	f.anticips = append(f.anticips, *a)
	return nil
}
func (f *fakeStore) ListAnticipations(ctx context.Context, providerID string) ([]AnticipationRequest, error) {
	return f.anticips, nil
}
func (f *fakeStore) SettledCents(ctx context.Context, providerID string) (int64, error) {
	var total int64
	for _, r := range f.recs {
		if f.statuses[r.ID] == "settled" {
			total += r.AmountCents
		}
	}
	return total, nil
}
func (f *fakeStore) PaymentIDsWithReceivable(ctx context.Context, providerID string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, r := range f.recs {
		out[r.PaymentID] = true
	}
	return out, nil
}
func (f *fakeStore) InsertReport(ctx context.Context, rep *ReconciliationReport, providerID, actorID string) error {
	f.reports = append(f.reports, *rep)
	return nil
}
func (f *fakeStore) ListReports(ctx context.Context, providerID string) ([]ReconciliationReport, error) {
	return f.reports, nil
}

type fakeWallet struct {
	credited []string
	fail     bool
}

func (f *fakeWallet) PostEntry(ctx context.Context, providerID, accountID, direction string, cents int64, ref, paymentID string) error {
	if f.fail {
		return errors.New("wallet down")
	}
	f.credited = append(f.credited, ref)
	return nil
}

type fakeCharge struct {
	payments []ChargePayment
}

func (f *fakeCharge) ListPayments(ctx context.Context, providerID, status string) ([]ChargePayment, error) {
	return f.payments, nil
}

func TestRunSettlementSaga(t *testing.T) {
	store := newFakeStore()
	wallet := &fakeWallet{}
	svc := NewService(store, wallet, &fakeCharge{})
	ctx := context.Background()
	svc.CreateReceivable(ctx, "prov", "acc-1", "pay-1", 1000, "2025-01-01")
	svc.CreateReceivable(ctx, "prov", "acc-1", "pay-2", 2000, "2099-01-01") // future

	run, err := svc.RunSettlement(ctx, "prov", "2025-06-01", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if run.SettledCount != 1 || run.SettledCents != 1000 {
		t.Errorf("run = %+v, want 1/1000", run)
	}
	if len(wallet.credited) != 1 {
		t.Fatalf("credits = %v", wallet.credited)
	}
	var settledID string
	for id, s := range store.statuses {
		if s == "settled" {
			settledID = id
		}
	}
	if settledID == "" {
		t.Error("no receivable settled")
	}
}

func TestRunSettlementCreditFailureReverts(t *testing.T) {
	store := newFakeStore()
	wallet := &fakeWallet{fail: true}
	svc := NewService(store, wallet, &fakeCharge{})
	ctx := context.Background()
	r, _ := svc.CreateReceivable(ctx, "prov", "acc-1", "pay-1", 1000, "2025-01-01")

	if _, err := svc.RunSettlement(ctx, "prov", "2025-06-01", "u"); err == nil {
		t.Fatal("expected error")
	}
	if store.statuses[r.ID] != "scheduled" {
		t.Errorf("status = %q, want reverted to scheduled", store.statuses[r.ID])
	}
}

func TestAnticipationSimulation(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeWallet{}, &fakeCharge{})
	ctx := context.Background()
	r, _ := svc.CreateReceivable(ctx, "prov", "acc-1", "", 10000, "2025-01-01")

	a, err := svc.CreateAnticipation(ctx, "prov", r.ID, 8000, 250)
	if err != nil {
		t.Fatal(err)
	}
	if a.NetCents != 7800 || a.Status != "simulated" {
		t.Errorf("net = %d status = %q, want 7800/simulated", a.NetCents, a.Status)
	}
	// not found + already settled
	if _, err := svc.CreateAnticipation(ctx, "prov", "nope", 100, 100); !errors.Is(err, ErrNotFound) {
		t.Error("unknown receivable accepted")
	}
	store.statuses[r.ID] = "settled"
	if _, err := svc.CreateAnticipation(ctx, "prov", r.ID, 100, 100); !errors.Is(err, ErrInvalidTransition) {
		t.Error("settled receivable accepted for anticipation")
	}
	// bad fee
	store.statuses[r.ID] = "scheduled"
	if _, err := svc.CreateAnticipation(ctx, "prov", r.ID, 100, 10001); !errors.Is(err, ErrInvalidInput) {
		t.Error("fee > 10000 accepted")
	}
}

func TestReconciliationDivergence(t *testing.T) {
	store := newFakeStore()
	charge := &fakeCharge{payments: []ChargePayment{
		{ID: "pay-1", AmountCents: 1000}, {ID: "pay-2", AmountCents: 2000},
	}}
	svc := NewService(store, &fakeWallet{}, charge)
	ctx := context.Background()
	r, _ := svc.CreateReceivable(ctx, "prov", "acc-1", "pay-1", 1000, "2025-01-01")
	store.statuses[r.ID] = "settled"

	rep, err := svc.RunReconciliation(ctx, "prov", "2025-06", "u")
	if err != nil {
		t.Fatal(err)
	}
	if rep.CapturedCents != 3000 || rep.SettledCents != 1000 || rep.DivergentCount != 1 {
		t.Errorf("report = %+v, want 3000/1000/1", rep)
	}
}
