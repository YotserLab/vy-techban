package domain

// MDRCalculation is the acquirer fee estimate for a sandbox operation.
// The adopted sandbox has no approved production MDR table, so the default
// strategy deliberately returns zero rather than inventing rates.
type MDRCalculation struct {
	Bps        int64
	FixedCents int64
	TotalCents int64
}

// MDRStrategy is the interchangeable fee/MDR calculation algorithm used by
// payment-method handlers.
type MDRStrategy interface {
	Calculate(amountCents int64) MDRCalculation
}

// ZeroSandboxMDRStrategy preserves the current sandbox behavior: no MDR is
// charged because no real acquirer rate contract exists.
type ZeroSandboxMDRStrategy struct{}

func (ZeroSandboxMDRStrategy) Calculate(amountCents int64) MDRCalculation {
	if amountCents < 0 {
		amountCents = 0
	}
	return MDRCalculation{}
}
