// Package natsadapter implements JetStream command enqueueing and consumption.
package natsadapter

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/charge-service/internal/domain"
)

// CommandBus publishes command objects to the service-owned JetStream stream.
type CommandBus struct {
	js jetstream.JetStream
}

func NewCommandBus(js jetstream.JetStream) *CommandBus {
	return &CommandBus{js: js}
}

// Enqueue publishes with the command id as JetStream message id so publish
// retries inside the deduplication window do not create extra messages.
func (b *CommandBus) Enqueue(ctx context.Context, command domain.CommandEnvelope) error {
	payload, err := json.Marshal(command)
	if err != nil {
		return err
	}
	// PAY-R15a
	_, err = b.js.Publish(ctx, command.Subject(), payload, jetstream.WithMsgID(command.ID))
	return err
}

// CommandConsumer is the inbound durable worker for charge commands.
type CommandConsumer struct {
	js         jetstream.JetStream
	dispatcher *domain.CommandDispatcher
	log        *slog.Logger
}

func NewCommandConsumer(js jetstream.JetStream, dispatcher *domain.CommandDispatcher, log *slog.Logger) *CommandConsumer {
	return &CommandConsumer{js: js, dispatcher: dispatcher, log: log}
}

// Run consumes until ctx is cancelled. Malformed or permanently invalid
// commands are acknowledged after logging; transient failures are nacked.
func (c *CommandConsumer) Run(ctx context.Context) {
	cons, err := platform.EnsureSubjectConsumer(ctx, c.js, "CHARGE_EVENTS", "charge-commands", "charge.command.>")
	if err != nil {
		c.log.Warn("command consumer setup failed", "err", err)
		return
	}
	it, err := cons.Messages()
	if err != nil {
		c.log.Warn("command messages iterator failed", "err", err)
		return
	}
	for {
		msg, err := it.Next()
		if err != nil {
			if ctx.Err() == nil {
				c.log.Warn("command iterator ended", "err", err)
			}
			return
		}
		var command domain.CommandEnvelope
		if err := json.Unmarshal(msg.Data(), &command); err != nil {
			c.log.Warn("malformed command dropped", "err", err)
			_ = msg.Ack()
			continue
		}
		if err := c.dispatcher.Dispatch(ctx, command); err != nil {
			if domain.IsPermanentCommandError(err) {
				c.log.Warn("command permanently rejected", "type", command.Type, "commandId", command.ID, "err", err)
				_ = msg.Ack()
				continue
			}
			c.log.Warn("command dispatch failed", "type", command.Type, "commandId", command.ID, "err", err)
			_ = msg.Nak()
			continue
		}
		_ = msg.Ack()
	}
}
