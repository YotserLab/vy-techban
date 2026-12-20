package domain

import "context"

// ReceivableSettlementSteps are the variable steps of the settlement saga.
// The pipeline fixes their order; concrete implementations own persistence
// and wallet integration details.
type ReceivableSettlementSteps interface {
	Due(ctx context.Context, providerID, upTo string) ([]Receivable, error)
	Claim(ctx context.Context, r Receivable) (bool, error)
	Credit(ctx context.Context, r Receivable) error
	Confirm(ctx context.Context, r Receivable) error
	Compensate(ctx context.Context, r Receivable) error
}

// SettlementPipeline is the template method for settling due receivables.
type SettlementPipeline struct {
	steps ReceivableSettlementSteps
}

func NewSettlementPipeline(steps ReceivableSettlementSteps) *SettlementPipeline {
	return &SettlementPipeline{steps: steps}
}

// Execute fixes the saga order: load due, claim, credit, confirm; failed
// credits compensate the claim and stop the run.
func (p *SettlementPipeline) Execute(ctx context.Context, providerID, upTo string) (int, int64, error) {
	// SET-R02
	due, err := p.steps.Due(ctx, providerID, upTo)
	if err != nil {
		return 0, 0, err
	}
	settledCount := 0
	settledCents := int64(0)
	for _, r := range due {
		// SET-R03
		claimed, err := p.steps.Claim(ctx, r)
		if err != nil {
			return 0, 0, err
		}
		if !claimed {
			continue
		}
		// SET-R04
		if err := p.steps.Credit(ctx, r); err != nil {
			_ = p.steps.Compensate(ctx, r)
			return 0, 0, err
		}
		// SET-R05
		if err := p.steps.Confirm(ctx, r); err != nil {
			return 0, 0, err
		}
		settledCount++
		settledCents += r.AmountCents
	}
	return settledCount, settledCents, nil
}

type receivableSettlementSteps struct {
	mediator *SettlementMediator
}

func newReceivableSettlementSteps(mediator *SettlementMediator) receivableSettlementSteps {
	return receivableSettlementSteps{mediator: mediator}
}

func (s receivableSettlementSteps) Due(ctx context.Context, providerID, upTo string) ([]Receivable, error) {
	return s.mediator.dueReceivables(ctx, providerID, upTo)
}

func (s receivableSettlementSteps) Claim(ctx context.Context, r Receivable) (bool, error) {
	return s.mediator.claimReceivable(ctx, r)
}

func (s receivableSettlementSteps) Credit(ctx context.Context, r Receivable) error {
	return s.mediator.creditWallet(ctx, r)
}

func (s receivableSettlementSteps) Confirm(ctx context.Context, r Receivable) error {
	return s.mediator.confirmReceivable(ctx, r)
}

func (s receivableSettlementSteps) Compensate(ctx context.Context, r Receivable) error {
	return s.mediator.compensateReceivable(ctx, r)
}

// ChargeReconciliationSteps are the variable data-access steps of the
// reconciliation pipeline.
type ChargeReconciliationSteps interface {
	CapturedPayments(ctx context.Context, providerID string) ([]ChargePayment, error)
	SettledCents(ctx context.Context, providerID string) (int64, error)
	LinkedPaymentIDs(ctx context.Context, providerID string, paymentIDs []string) (map[string]bool, error)
}

// ReconciliationPipeline is the template method for charge versus settlement
// reconciliation.
type ReconciliationPipeline struct {
	steps ChargeReconciliationSteps
}

func NewReconciliationPipeline(steps ChargeReconciliationSteps) *ReconciliationPipeline {
	return &ReconciliationPipeline{steps: steps}
}

// Execute fixes the comparison order: load captured payments, load settled
// cents, resolve linked receivables, then count divergences.
func (p *ReconciliationPipeline) Execute(ctx context.Context, providerID string, rep *ReconciliationReport) error {
	// SET-R09
	captured, err := p.steps.CapturedPayments(ctx, providerID)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(captured))
	for _, payment := range captured {
		rep.CapturedCents += payment.AmountCents
		ids = append(ids, payment.ID)
	}
	rep.SettledCents, err = p.steps.SettledCents(ctx, providerID)
	if err != nil {
		return err
	}
	linked, err := p.steps.LinkedPaymentIDs(ctx, providerID, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !linked[id] {
			rep.DivergentCount++
		}
	}
	rep.Details = "captured payments without receivable"
	return nil
}

type chargeReconciliationSteps struct {
	mediator *SettlementMediator
}

func newChargeReconciliationSteps(mediator *SettlementMediator) chargeReconciliationSteps {
	return chargeReconciliationSteps{mediator: mediator}
}

func (s chargeReconciliationSteps) CapturedPayments(ctx context.Context, providerID string) ([]ChargePayment, error) {
	return s.mediator.capturedPayments(ctx, providerID)
}

func (s chargeReconciliationSteps) SettledCents(ctx context.Context, providerID string) (int64, error) {
	return s.mediator.settledCents(ctx, providerID)
}

func (s chargeReconciliationSteps) LinkedPaymentIDs(ctx context.Context, providerID string, paymentIDs []string) (map[string]bool, error) {
	return s.mediator.linkedPaymentIDs(ctx, providerID, paymentIDs)
}
