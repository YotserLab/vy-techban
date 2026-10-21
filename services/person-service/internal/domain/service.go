package domain

import "context"

// ---- driven ports (owned by the domain, implemented by adapters) ----

// Store is the driven port for persistence of this bounded context.
// Domain-specific methods are declared here; adapters/postgres implements.
type Store interface {
	Ping(ctx context.Context) error
}

// Publisher is the driven port for domain events (NATS JetStream).
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Service implements the driving port: the use cases of this bounded
// context. It orchestrates driven ports and holds no I/O concerns.
type Service struct {
	store Store
	pub   Publisher
}

func NewService(store Store, pub Publisher) *Service {
	return &Service{store: store, pub: pub}
}

// Status is a placeholder use case proving the wiring end to end.
func (s *Service) Status(ctx context.Context) (map[string]string, error) {
	if s.store == nil {
		return map[string]string{"db": "not configured"}, nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return nil, err
	}
	return map[string]string{"db": "up"}, nil
}
