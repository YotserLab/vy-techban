package domain

// PaymentState is the explicit state representation for the payment
// lifecycle. State objects own transition capabilities; persistence still
// applies the transition atomically in the store.
type PaymentState interface {
	Name() string
	ManualTransitions() []string
	RefundTransition() (string, bool)
}

// AuthorizedPaymentState is the only state manually mutable by operators.
type AuthorizedPaymentState struct{}

func (AuthorizedPaymentState) Name() string { return "authorized" }
func (AuthorizedPaymentState) ManualTransitions() []string {
	return []string{"captured", "cancelled", "failed"}
}
func (AuthorizedPaymentState) RefundTransition() (string, bool) { return "", false }

// CapturedPaymentState is terminal for manual updates but refundable.
type CapturedPaymentState struct{}

func (CapturedPaymentState) Name() string                { return "captured" }
func (CapturedPaymentState) ManualTransitions() []string { return nil }
func (CapturedPaymentState) RefundTransition() (string, bool) {
	return "refunded", true
}

// CancelledPaymentState is terminal.
type CancelledPaymentState struct{}

func (CancelledPaymentState) Name() string                     { return "cancelled" }
func (CancelledPaymentState) ManualTransitions() []string      { return nil }
func (CancelledPaymentState) RefundTransition() (string, bool) { return "", false }

// FailedPaymentState is terminal.
type FailedPaymentState struct{}

func (FailedPaymentState) Name() string                     { return "failed" }
func (FailedPaymentState) ManualTransitions() []string      { return nil }
func (FailedPaymentState) RefundTransition() (string, bool) { return "", false }

// RefundedPaymentState is terminal.
type RefundedPaymentState struct{}

func (RefundedPaymentState) Name() string                     { return "refunded" }
func (RefundedPaymentState) ManualTransitions() []string      { return nil }
func (RefundedPaymentState) RefundTransition() (string, bool) { return "", false }

var paymentStates = []PaymentState{
	AuthorizedPaymentState{},
	CapturedPaymentState{},
	CancelledPaymentState{},
	FailedPaymentState{},
	RefundedPaymentState{},
}

var manualPaymentSourcesByTarget = func() map[string][]string {
	sources := map[string][]string{}
	for _, state := range paymentStates {
		for _, target := range state.ManualTransitions() {
			sources[target] = append(sources[target], state.Name())
		}
	}
	return sources
}()

func paymentStateFor(status string) (PaymentState, bool) {
	for _, state := range paymentStates {
		if state.Name() == status {
			return state, true
		}
	}
	return nil, false
}

func canRefundPayment(status string) bool {
	state, ok := paymentStateFor(status)
	if !ok {
		return false
	}
	_, refundable := state.RefundTransition()
	return refundable
}
