package domain

import "context"

// Driven ports — owned by the hexagon, implemented by adapters.
// Declared here (consumer side) so the domain never imports adapter code
// and no import cycle forms with the driving-port package.

// Store is the driven port for persistence of this bounded context.
type Store interface {
	Ping(ctx context.Context) error
	CreateGrant(ctx context.Context, providerID, userID, accountID string) (*Grant, error)
	ListGrants(ctx context.Context, providerID, userID string) ([]Grant, error)
	RevokeGrant(ctx context.Context, providerID, id string) error
	HasGrant(ctx context.Context, providerID, userID, accountID string) (bool, error)
}

// Publisher is the driven port for domain events (NATS JetStream).
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}
