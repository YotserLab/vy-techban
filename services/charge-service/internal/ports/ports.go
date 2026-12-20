// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreatePayment(ctx context.Context, providerID, partnerID, personID, method string, amountCents int64, currency, externalID, idemKey string) (*domain.Payment, bool, error)
	GetPayment(ctx context.Context, providerID, id string) (*domain.Payment, error)
	ListPayments(ctx context.Context, providerID, status string) ([]domain.Payment, error)
	SetPaymentStatus(ctx context.Context, providerID, id, status string) error
	CapturePayment(ctx context.Context, providerID, terminalID, partnerID, personID, method string, amountCents int64, currency, channel, idemKey string) (*domain.Payment, *domain.Capture, bool, error)
	EnqueueTransaction(ctx context.Context, providerID, partnerID, personID, method string, amountCents int64, currency, externalID, idemKey string) (*domain.CommandReceipt, error)
	EnqueueRefund(ctx context.Context, providerID, paymentID, idemKey string) (*domain.CommandReceipt, error)
	RefundPayment(ctx context.Context, providerID, paymentID, idemKey string) (*domain.Refund, bool, error)
	ListCaptures(ctx context.Context, providerID, personID string) ([]domain.CaptureView, error)
}
