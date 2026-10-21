// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	CreateNotification(ctx context.Context, providerID, channel, recipient, subject, body string) (*domain.Notification, error)
	NotifyEvent(ctx context.Context, providerID, event, payload string) (*domain.Notification, error)
	ListNotifications(ctx context.Context, providerID string) ([]domain.Notification, error)
	DispatchPending(ctx context.Context, providerID string) (int64, error)
}
