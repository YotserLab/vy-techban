package domain

import (
	"context"
	"errors"
	"strings"
)

const (
	CommandTypeTransaction = "transaction"
	CommandTypeRefund      = "refund"
)

// CommandEnvelope is the serializable command object queued in JetStream.
type CommandEnvelope struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	IdempotencyKey string `json:"idempotencyKey"`
	ProviderID     string `json:"providerId"`
	PartnerID      string `json:"partnerId,omitempty"`
	PersonID       string `json:"personId,omitempty"`
	PaymentID      string `json:"paymentId,omitempty"`
	Method         string `json:"method,omitempty"`
	AmountCents    int64  `json:"amountCents,omitempty"`
	Currency       string `json:"currency,omitempty"`
	ExternalID     string `json:"externalId,omitempty"`
}

func (c CommandEnvelope) Subject() string {
	return "charge.command." + c.Type
}

// Validate rejects malformed commands before they are queued or dispatched.
// PAY-R15, PAY-R15a
func (c CommandEnvelope) Validate() error {
	return NewCommandValidationChain().Validate(c)
}

// CommandReceipt is returned after a command is accepted by the durable bus.
type CommandReceipt struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

// CommandBus is the driven port used to enqueue commands.
type CommandBus interface {
	Enqueue(ctx context.Context, command CommandEnvelope) error
}

// PermanentCommandError marks command input/domain errors that redelivery
// cannot fix. Infrastructure errors remain retryable.
type PermanentCommandError struct{ Err error }

func (e PermanentCommandError) Error() string { return e.Err.Error() }
func (e PermanentCommandError) Unwrap() error { return e.Err }

func permanentCommandError(err error) error {
	return PermanentCommandError{Err: err}
}

// IsPermanentCommandError reports whether redelivery cannot fix the failure.
func IsPermanentCommandError(err error) bool {
	var permanent PermanentCommandError
	return errors.As(err, &permanent)
}

// CommandDispatcher is the receiver that rehydrates command objects into
// service operations after JetStream delivery.
type CommandDispatcher struct {
	service *Service
}

func NewCommandDispatcher(service *Service) *CommandDispatcher {
	return &CommandDispatcher{service: service}
}

func (d *CommandDispatcher) Dispatch(ctx context.Context, command CommandEnvelope) error {
	// PAY-R15a
	if err := command.Validate(); err != nil {
		return permanentCommandError(err)
	}
	switch command.Type {
	case CommandTypeTransaction:
		// PAY-R15a
		_, _, err := d.service.CreatePayment(ctx, command.ProviderID, command.PartnerID,
			command.PersonID, command.Method, command.AmountCents, command.Currency,
			command.ExternalID, command.IdempotencyKey)
		if err != nil {
			if errors.Is(err, ErrInvalidInput) {
				return permanentCommandError(err)
			}
			return err
		}
		return nil
	case CommandTypeRefund:
		// PAY-R15b, PAY-R15c
		_, _, err := d.service.RefundPayment(ctx, command.ProviderID, command.PaymentID, command.IdempotencyKey)
		if err != nil {
			if errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrInvalidTransition) || errors.Is(err, ErrNotFound) {
				return permanentCommandError(err)
			}
			return err
		}
		return nil
	default:
		return permanentCommandError(ErrInvalidInput)
	}
}

func normalizeCommandMethod(method string) string {
	return strings.ToLower(strings.TrimSpace(method))
}
