// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import (
	"context"

	"github.com/yotserlab/vy-techban-ms/services/whitelabel-service/internal/domain"
)

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
	UpsertSetting(ctx context.Context, ownerKind, ownerID, key, value, actorID string) (*domain.Setting, error)
	ListSettings(ctx context.Context, ownerKind, ownerID string) ([]domain.Setting, error)
	SettingHistory(ctx context.Context, ownerKind, ownerID, key string) ([]domain.Setting, error)
	CreateRef(ctx context.Context, providerID, kind, code, name, meta string) (*domain.Ref, error)
	ListRefs(ctx context.Context, providerID, kind string) ([]domain.Ref, error)
	UpdateRef(ctx context.Context, providerID, id string, name *string, active *bool) (*domain.Ref, error)
	CreateWindow(ctx context.Context, providerID, title, startsAt, endsAt string) (*domain.MaintenanceWindow, error)
	ListWindows(ctx context.Context, providerID string) ([]domain.MaintenanceWindow, error)
	CloseWindow(ctx context.Context, providerID, id string) error
}
