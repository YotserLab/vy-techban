package domain

// CommandValidator is one validation responsibility in the command chain.
type CommandValidator interface {
	// PAY-R15a
	Validate(CommandEnvelope) error
}

type commandValidationLink struct {
	step CommandValidator
	next CommandValidator
}

func (l commandValidationLink) Validate(command CommandEnvelope) error {
	// PAY-R15a
	if err := l.step.Validate(command); err != nil {
		return err
	}
	if l.next == nil {
		return nil
	}
	return l.next.Validate(command)
}

func newCommandValidationChain(steps ...CommandValidator) CommandValidator {
	var chain CommandValidator
	for i := len(steps) - 1; i >= 0; i-- {
		chain = commandValidationLink{step: steps[i], next: chain}
	}
	return chain
}

// NewCommandValidationChain composes validation in the same order used
// before enqueueing and after JetStream delivery.
func NewCommandValidationChain() CommandValidator {
	return newCommandValidationChain(
		RequiredCommandFieldsValidator{},
		TransactionCommandValidator{},
		RefundCommandValidator{},
	)
}

// RequiredCommandFieldsValidator rejects commands missing durable identity
// or using an unknown command type.
type RequiredCommandFieldsValidator struct{}

func (RequiredCommandFieldsValidator) Validate(command CommandEnvelope) error {
	// PAY-R15a
	if command.ID == "" || command.IdempotencyKey == "" || command.ProviderID == "" {
		return ErrInvalidInput
	}
	if command.Type != CommandTypeTransaction && command.Type != CommandTypeRefund {
		return ErrInvalidInput
	}
	return nil
}

// TransactionCommandValidator validates only transaction commands.
type TransactionCommandValidator struct{}

func (TransactionCommandValidator) Validate(command CommandEnvelope) error {
	if command.Type != CommandTypeTransaction {
		return nil
	}
	// PAY-R01, PAY-R15a
	if !paymentMethods[command.Method] || command.AmountCents <= 0 {
		return ErrInvalidInput
	}
	return nil
}

// RefundCommandValidator validates only refund commands.
type RefundCommandValidator struct{}

func (RefundCommandValidator) Validate(command CommandEnvelope) error {
	if command.Type != CommandTypeRefund {
		return nil
	}
	// PAY-R15a
	if command.PaymentID == "" {
		return ErrInvalidInput
	}
	return nil
}
