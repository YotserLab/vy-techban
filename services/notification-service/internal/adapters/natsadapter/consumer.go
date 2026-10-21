// Package natsadapter contains the inbound JetStream consumer that
// turns domain events from sibling service streams into notifications.
package natsadapter

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/ports"
)

// Consumer attaches a durable consumer to each configured event stream
// and converts every message into a notification via the driving port.
type Consumer struct {
	js      jetstream.JetStream
	svc     ports.Service
	streams []string
	log     *slog.Logger
}

func NewConsumer(js jetstream.JetStream, svc ports.Service, streams []string, log *slog.Logger) *Consumer {
	return &Consumer{js: js, svc: svc, streams: streams, log: log}
}

// Run consumes until ctx is cancelled; each stream gets its own
// durable subscription so a slow/absent stream does not stall others.
func (c *Consumer) Run(ctx context.Context, ensure func(context.Context, jetstream.JetStream, string, string) (jetstream.Consumer, error)) {
	for _, stream := range c.streams {
		cons, err := ensure(ctx, c.js, stream, "notification")
		if err != nil {
			c.log.Warn("consumer setup failed", "stream", stream, "err", err)
			continue
		}
		it, err := cons.Messages()
		if err != nil {
			c.log.Warn("messages iterator failed", "stream", stream, "err", err)
			continue
		}
		go c.consume(ctx, stream, it)
	}
	<-ctx.Done()
}

func (c *Consumer) consume(ctx context.Context, stream string, it jetstream.MessagesContext) {
	for {
		msg, err := it.Next()
		if err != nil {
			if ctx.Err() == nil {
				c.log.Warn("message iterator ended", "stream", stream, "err", err)
			}
			return
		}
		providerID := eventProvider(msg.Data())
		if _, err := c.svc.NotifyEvent(ctx, providerID, msg.Subject(), string(msg.Data())); err != nil {
			c.log.Warn("notify event failed", "subject", msg.Subject(), "err", err)
			// Nack with redelivery: a transient store failure must not
			// drop the event (at-least-once; chaos target).
			_ = msg.Nak()
			continue
		}
		_ = msg.Ack()
	}
}

// eventProvider extracts provider_id/providerId from the event payload.
func eventProvider(data []byte) string {
	var p struct {
		ProviderID string `json:"providerId"`
	}
	_ = json.Unmarshal(data, &p)
	return p.ProviderID
}
