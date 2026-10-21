// Package natsadapter implements the domain.Publisher driven port over
// NATS JetStream.
package natsadapter

import (
	"context"

	"github.com/nats-io/nats.go/jetstream"
)

// Publisher publishes domain events. Subject convention:
// <domain>.<entity>.<event> (e.g. charge.payment.captured).
type Publisher struct {
	js jetstream.JetStream
}

func New(js jetstream.JetStream) *Publisher {
	return &Publisher{js: js}
}

func (p *Publisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(ctx, subject, payload)
	return err
}
