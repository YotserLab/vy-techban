// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/wallet-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateAccount(ctx context.Context, providerID, personID, partnerID, kind, currency string) (*domain.Account, error)
	ListAccounts(ctx context.Context, providerID string) ([]domain.Account, error)
	Balance(ctx context.Context, providerID, accountID string) (int64, error)
	PostEntry(ctx context.Context, providerID, accountID, direction string, amountCents int64, reference, paymentID string) (*domain.LedgerEntry, error)
	ListEntries(ctx context.Context, providerID, accountID string) ([]domain.LedgerEntry, error)
	CreateScheduledPayment(ctx context.Context, providerID, accountID, beneficiary string, amountCents int64, scheduledFor, createdBy string) (*domain.ScheduledPayment, error)
	ListScheduledPayments(ctx context.Context, providerID string) ([]domain.ScheduledPayment, error)
}
