// Package natsadapter contains the inbound JetStream consumer that
// records every domain event into the immutable audit trail.
package natsadapter

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/yotserlab/vy-techban-ms/services/audit-service/internal/ports"
)

// Consumer attaches a durable consumer to each configured event stream
// and records every message in the audit trail via the driving port.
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
		cons, err := ensure(ctx, c.js, stream, "audit")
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
		meta, err := msg.Metadata()
		if err != nil {
			_ = msg.Nak()
			continue
		}
		err = c.svc.RecordEvent(ctx, eventProvider(msg.Data()),
			stream, msg.Subject(), meta.Sequence.Stream, string(msg.Data()))
		if err != nil {
			c.log.Warn("record event failed", "subject", msg.Subject(), "err", err)
			// Nack with redelivery: a transient store failure must not
			// drop the event (at-least-once; chaos target).
			_ = msg.Nak()
			continue
		}
		_ = msg.Ack()
	}
}

// eventProvider extracts providerId from the event payload.
func eventProvider(data []byte) string {
	var p struct {
		ProviderID string `json:"providerId"`
	}
	_ = json.Unmarshal(data, &p)
	return p.ProviderID
}
