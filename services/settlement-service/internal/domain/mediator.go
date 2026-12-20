package domain

import "context"

// SettlementMediator coordinates the saga collaborators. Store, wallet and
// charge remain independent colleagues; pipeline steps ask the mediator for
// each interaction instead of composing those collaborators themselves.
type SettlementMediator struct {
	store  Store
	wallet WalletCreditor
	charge ChargeReader
}

func NewSettlementMediator(store Store, wallet WalletCreditor, charge ChargeReader) *SettlementMediator {
	return &SettlementMediator{store: store, wallet: wallet, charge: charge}
}

// SettleDue coordinates the settlement pipeline through the mediator.
func (m *SettlementMediator) SettleDue(ctx context.Context, providerID, upTo string) (int, int64, error) {
	return NewSettlementPipeline(newReceivableSettlementSteps(m)).Execute(ctx, providerID, upTo)
}

// ReconcileCharges coordinates the reconciliation pipeline through the mediator.
func (m *SettlementMediator) ReconcileCharges(ctx context.Context, providerID string, rep *ReconciliationReport) error {
	return NewReconciliationPipeline(newChargeReconciliationSteps(m)).Execute(ctx, providerID, rep)
}

func (m *SettlementMediator) dueReceivables(ctx context.Context, providerID, upTo string) ([]Receivable, error) {
	return m.store.DueReceivables(ctx, providerID, upTo)
}

func (m *SettlementMediator) claimReceivable(ctx context.Context, r Receivable) (bool, error) {
	return m.store.ClaimReceivable(ctx, r.ID)
}

func (m *SettlementMediator) creditWallet(ctx context.Context, r Receivable) error {
	return m.wallet.PostEntry(ctx, r.ProviderID, r.AccountID, "credit", r.AmountCents, "settlement:"+r.ID, r.PaymentID)
}

func (m *SettlementMediator) confirmReceivable(ctx context.Context, r Receivable) error {
	return m.store.SettleReceivable(ctx, r.ProviderID, r.ID)
}

func (m *SettlementMediator) compensateReceivable(ctx context.Context, r Receivable) error {
	return m.store.UnclaimReceivable(ctx, r.ID)
}

func (m *SettlementMediator) capturedPayments(ctx context.Context, providerID string) ([]ChargePayment, error) {
	return m.charge.ListPayments(ctx, providerID, "captured")
}

func (m *SettlementMediator) settledCents(ctx context.Context, providerID string) (int64, error) {
	return m.store.SettledCents(ctx, providerID)
}

func (m *SettlementMediator) linkedPaymentIDs(ctx context.Context, providerID string, paymentIDs []string) (map[string]bool, error) {
	return m.store.PaymentIDsWithReceivable(ctx, providerID, paymentIDs)
}
