package domain

import (
	"context"
	"errors"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInvalidTransition = errors.New("invalid transition")
)

// Receivable is a scheduled amount due to a wallet account, usually
// generated from a captured payment (payment_id is a cross-service
// reference — charge-service owns it).
type Receivable struct {
	ID          string `json:"id"`
	ProviderID  string `json:"providerId"`
	AccountID   string `json:"accountId"`
	PaymentID   string `json:"paymentId,omitempty"`
	AmountCents int64  `json:"amountCents"`
	DueDate     string `json:"dueDate"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
}

// SettlementRun summarizes one settle pass.
type SettlementRun struct {
	ID           string `json:"id"`
	ProviderID   string `json:"providerId"`
	UpTo         string `json:"upTo"`
	SettledCount int    `json:"settledCount"`
	SettledCents int64  `json:"settledCents"`
	CreatedAt    string `json:"createdAt"`
}

// AnticipationRequest is a SIMULATION ONLY — never executed.
type AnticipationRequest struct {
	ID             string `json:"id"`
	ProviderID     string `json:"providerId"`
	ReceivableID   string `json:"receivableId"`
	RequestedCents int64  `json:"requestedCents"`
	FeeBps         int64  `json:"feeBps"`
	NetCents       int64  `json:"netCents"`
	Status         string `json:"status"`
	CreatedAt      string `json:"createdAt"`
}

// ReconciliationReport compares captured payments vs settled receivables.
type ReconciliationReport struct {
	ID             string `json:"id"`
	Period         string `json:"period"`
	CapturedCents  int64  `json:"capturedCents"`
	SettledCents   int64  `json:"settledCents"`
	DivergentCount int    `json:"divergentCount"`
	Details        string `json:"details"`
	CreatedAt      string `json:"createdAt"`
}

// ---- driven ports (owned by the domain) ----

// Store is the driven port for persistence.
type Store interface {
	Ping(ctx context.Context) error
	CreateReceivable(ctx context.Context, r *Receivable) error
	ListReceivables(ctx context.Context, providerID, status string) ([]Receivable, error)
	DueReceivables(ctx context.Context, providerID, upTo string) ([]Receivable, error)
	// ClaimReceivable marks scheduled→settling. False means someone else
	// claimed it (concurrent run) — caller must skip.
	ClaimReceivable(ctx context.Context, id string) (bool, error)
	// SettleReceivable marks settling→settled with outbox event.
	SettleReceivable(ctx context.Context, providerID, id string) error
	// UnclaimReceivable reverts settling→scheduled (credit failed).
	UnclaimReceivable(ctx context.Context, id string) error
	InsertRun(ctx context.Context, run *SettlementRun, actorID string) error
	ListRuns(ctx context.Context, providerID string) ([]SettlementRun, error)
	ReceivableStatus(ctx context.Context, providerID, id string) (string, error)
	InsertAnticipation(ctx context.Context, a *AnticipationRequest) error
	ListAnticipations(ctx context.Context, providerID string) ([]AnticipationRequest, error)
	SettledCents(ctx context.Context, providerID string) (int64, error)
	PaymentIDsWithReceivable(ctx context.Context, providerID string, paymentIDs []string) (map[string]bool, error)
	InsertReport(ctx context.Context, rep *ReconciliationReport, providerID, actorID string) error
	ListReports(ctx context.Context, providerID string) ([]ReconciliationReport, error)
}

// WalletCreditor is the driven port for wallet-service's internal API.
type WalletCreditor interface {
	PostEntry(ctx context.Context, providerID, accountID, direction string,
		amountCents int64, reference, paymentID string) error
}

// ChargeReader is the driven port for charge-service's internal API.
type ChargeReader interface {
	ListPayments(ctx context.Context, providerID, status string) ([]ChargePayment, error)
}

// ChargePayment is the projection settlement needs from charge-service.
type ChargePayment struct {
	ID          string `json:"id"`
	AmountCents int64  `json:"amountCents"`
	Status      string `json:"status"`
}

// Service implements the settlement use cases.
type Service struct {
	store  Store
	wallet WalletCreditor
	charge ChargeReader
}

func NewService(store Store, wallet WalletCreditor, charge ChargeReader) *Service {
	return &Service{store: store, wallet: wallet, charge: charge}
}

func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}

func (s *Service) CreateReceivable(ctx context.Context, providerID, accountID, paymentID string, amountCents int64, dueDate string) (*Receivable, error) {
	if providerID == "" || accountID == "" || amountCents <= 0 || dueDate == "" {
		return nil, ErrInvalidInput
	}
	r := &Receivable{
		ID: platform.NewID(), ProviderID: providerID, AccountID: accountID,
		PaymentID: paymentID, AmountCents: amountCents, DueDate: dueDate,
		Status: "scheduled", CreatedAt: nowRFC3339(),
	}
	if err := s.store.CreateReceivable(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) ListReceivables(ctx context.Context, providerID, status string) ([]Receivable, error) {
	return s.store.ListReceivables(ctx, providerID, status)
}

// RunSettlement settles due receivables. Saga per receivable:
// claim (scheduled→settling) → credit wallet → confirm (settling→settled).
// A failed credit reverts to scheduled; a crash leaves 'settling' visible
// for reconciliation/ops — the saga gap is documented, not hidden.
func (s *Service) RunSettlement(ctx context.Context, providerID, upTo, actorID string) (*SettlementRun, error) {
	if upTo == "" {
		upTo = nowRFC3339()
	}
	run := &SettlementRun{
		ID: platform.NewID(), ProviderID: providerID, UpTo: upTo, CreatedAt: nowRFC3339(),
	}
	due, err := s.store.DueReceivables(ctx, providerID, upTo)
	if err != nil {
		return nil, err
	}
	for _, r := range due {
		claimed, err := s.store.ClaimReceivable(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if !claimed {
			continue // claimed by a concurrent run
		}
		if err := s.wallet.PostEntry(ctx, providerID, r.AccountID, "credit",
			r.AmountCents, "settlement:"+r.ID, r.PaymentID); err != nil {
			_ = s.store.UnclaimReceivable(ctx, r.ID)
			return nil, err
		}
		if err := s.store.SettleReceivable(ctx, providerID, r.ID); err != nil {
			return nil, err
		}
		run.SettledCount++
		run.SettledCents += r.AmountCents
	}
	if err := s.store.InsertRun(ctx, run, actorID); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) ListRuns(ctx context.Context, providerID string) ([]SettlementRun, error) {
	return s.store.ListRuns(ctx, providerID)
}

// CreateAnticipation records a simulation — receivable must be scheduled;
// net = requested - requested*feeBps/10000. Never executes an advance.
func (s *Service) CreateAnticipation(ctx context.Context, providerID, receivableID string, requestedCents, feeBps int64) (*AnticipationRequest, error) {
	if receivableID == "" || requestedCents <= 0 || feeBps < 0 || feeBps > 10000 {
		return nil, ErrInvalidInput
	}
	status, err := s.store.ReceivableStatus(ctx, providerID, receivableID)
	if err != nil {
		return nil, err
	}
	if status != "scheduled" {
		return nil, ErrInvalidTransition
	}
	a := &AnticipationRequest{
		ID: platform.NewID(), ProviderID: providerID, ReceivableID: receivableID,
		RequestedCents: requestedCents, FeeBps: feeBps,
		NetCents: requestedCents - requestedCents*feeBps/10000,
		Status:   "simulated", CreatedAt: nowRFC3339(),
	}
	if err := s.store.InsertAnticipation(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) ListAnticipations(ctx context.Context, providerID string) ([]AnticipationRequest, error) {
	return s.store.ListAnticipations(ctx, providerID)
}

// RunReconciliation compares captured payments (charge-service) against
// settled receivables (this service) and persists a reproducible report.
func (s *Service) RunReconciliation(ctx context.Context, providerID, period, actorID string) (*ReconciliationReport, error) {
	rep := &ReconciliationReport{ID: platform.NewID(), Period: period, CreatedAt: nowRFC3339()}
	captured, err := s.charge.ListPayments(ctx, providerID, "captured")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(captured))
	for _, p := range captured {
		rep.CapturedCents += p.AmountCents
		ids = append(ids, p.ID)
	}
	rep.SettledCents, err = s.store.SettledCents(ctx, providerID)
	if err != nil {
		return nil, err
	}
	linked, err := s.store.PaymentIDsWithReceivable(ctx, providerID, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if !linked[id] {
			rep.DivergentCount++
		}
	}
	rep.Details = "captured payments without receivable"
	if err := s.store.InsertReport(ctx, rep, providerID, actorID); err != nil {
		return nil, err
	}
	return rep, nil
}

func (s *Service) ListReports(ctx context.Context, providerID string) ([]ReconciliationReport, error) {
	return s.store.ListReports(ctx, providerID)
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
