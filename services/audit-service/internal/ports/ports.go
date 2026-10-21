// Package ports declares the driving port consumed by inbound adapters
// (HTTP router, NATS consumers). Driven ports are owned by the domain
// (internal/domain) — Go interfaces live on the consumer side.
package ports

import "context"

// Service is the driving port implemented by domain.Service.
type Service interface {
	Status(ctx context.Context) (map[string]string, error)
}
