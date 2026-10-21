// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/settlement-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateReceivable(ctx context.Context, providerID, accountID, paymentID string, amountCents int64, dueDate string) (*domain.Receivable, error)
	ListReceivables(ctx context.Context, providerID, status string) ([]domain.Receivable, error)
	RunSettlement(ctx context.Context, providerID, upTo, actorID string) (*domain.SettlementRun, error)
	ListRuns(ctx context.Context, providerID string) ([]domain.SettlementRun, error)
	CreateAnticipation(ctx context.Context, providerID, receivableID string, requestedCents, feeBps int64) (*domain.AnticipationRequest, error)
	ListAnticipations(ctx context.Context, providerID string) ([]domain.AnticipationRequest, error)
	RunReconciliation(ctx context.Context, providerID, period, actorID string) (*domain.ReconciliationReport, error)
	ListReports(ctx context.Context, providerID string) ([]domain.ReconciliationReport, error)
}
