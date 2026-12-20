package platform

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// ConnectNATS establishes a NATS connection with production-oriented
// reconnect behavior and returns it plus a JetStream context.
func ConnectNATS(ctx context.Context, url, service string) (*nats.Conn, jetstream.JetStream, error) {
	nc, err := nats.Connect(url,
		nats.Name(service),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
		nats.Timeout(5*time.Second),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("nats connect: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("jetstream: %w", err)
	}
	// Verify the connection is usable, not just established.
	accCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := js.AccountInfo(accCtx); err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("jetstream account info: %w", err)
	}
	return nc, js, nil
}

// EnsureStream idempotently provisions the JetStream stream that owns
// the service's event subjects (convention: "<prefix>.<aggregate>.<event>").
// Every service that publishes via OutboxRelay must call it once at boot
// before the relay drains — publishing to an uncaptured subject fails
// with "no response from stream".
func EnsureStream(ctx context.Context, js jetstream.JetStream, prefix string) error {
	name := strings.ToUpper(strings.ReplaceAll(prefix, "-", "_"))
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     name + "_EVENTS",
		Subjects: []string{prefix + ".>"},
	})
	if err != nil {
		return fmt.Errorf("ensure stream %s: %w", name+"_EVENTS", err)
	}
	return nil
}

// EnsureConsumer idempotently provisions a durable pull consumer on an
// existing stream. Consumer services (notification, audit) call it once
// at boot for every stream they follow; a missing stream returns an
// error the caller should log and retry/skip, not crash on.
func EnsureConsumer(ctx context.Context, js jetstream.JetStream, stream, durable string) (jetstream.Consumer, error) {
	return ensureConsumer(ctx, js, stream, durable, ">")
}

// EnsureSubjectConsumer idempotently provisions a durable pull consumer for
// one filtered subject inside an existing service-owned stream.
func EnsureSubjectConsumer(ctx context.Context, js jetstream.JetStream, stream, durable, filterSubject string) (jetstream.Consumer, error) {
	return ensureConsumer(ctx, js, stream, durable, filterSubject)
}

func ensureConsumer(ctx context.Context, js jetstream.JetStream, stream, durable, filterSubject string) (jetstream.Consumer, error) {
	s, err := js.Stream(ctx, stream)
	if err != nil {
		return nil, fmt.Errorf("stream %s: %w", stream, err)
	}
	c, err := s.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       durable,
		FilterSubject: filterSubject,
		AckPolicy:     jetstream.AckExplicitPolicy,
	})
	if err != nil {
		return nil, fmt.Errorf("consumer %s on %s: %w", durable, stream, err)
	}
	return c, nil
}

// NATSCheck returns a readiness Check for a NATS connection.
func NATSCheck(nc *nats.Conn) Check {
	return func(_ context.Context) error {
		if nc == nil || !nc.IsConnected() {
			return fmt.Errorf("nats not connected")
		}
		return nil
	}
}
