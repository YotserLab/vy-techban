package natsadapter

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/domain"
)

type fakeJetstreamMsg struct {
	data    []byte
	subject string
	acked   bool
	nacked  bool
}

func (m *fakeJetstreamMsg) Metadata() (*jetstream.MsgMetadata, error) {
	return &jetstream.MsgMetadata{}, nil
}
func (m *fakeJetstreamMsg) Data() []byte                     { return m.data }
func (m *fakeJetstreamMsg) Headers() nats.Header             { return nil }
func (m *fakeJetstreamMsg) Subject() string                  { return m.subject }
func (m *fakeJetstreamMsg) Reply() string                    { return "" }
func (m *fakeJetstreamMsg) Ack() error                       { m.acked = true; return nil }
func (m *fakeJetstreamMsg) DoubleAck(context.Context) error  { m.acked = true; return nil }
func (m *fakeJetstreamMsg) Nak() error                       { m.nacked = true; return nil }
func (m *fakeJetstreamMsg) NakWithDelay(time.Duration) error { m.nacked = true; return nil }
func (m *fakeJetstreamMsg) InProgress() error                { return nil }
func (m *fakeJetstreamMsg) Term() error                      { return nil }
func (m *fakeJetstreamMsg) TermWithReason(string) error      { return nil }

type fakeMessages struct {
	msg  jetstream.Msg
	sent bool
}

func (f *fakeMessages) Next(...jetstream.NextOpt) (jetstream.Msg, error) {
	if f.sent {
		return nil, errors.New("iterator closed")
	}
	f.sent = true
	return f.msg, nil
}
func (f *fakeMessages) Stop()  {}
func (f *fakeMessages) Drain() {}

type failingNotifyService struct{}

func (f failingNotifyService) Status(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f failingNotifyService) CreateNotification(context.Context, string, string, string, string, string) (*domain.Notification, error) {
	return nil, errors.New("not used")
}
func (f failingNotifyService) NotifyEvent(context.Context, string, string, string) (*domain.Notification, error) {
	return nil, errors.New("store unavailable")
}
func (f failingNotifyService) ListNotifications(context.Context, string) ([]domain.Notification, error) {
	return nil, nil
}
func (f failingNotifyService) DispatchPending(context.Context, string) (int64, error) {
	return 0, nil
}

func TestStoreFailureNegativelyAcknowledgesEvent(t *testing.T) {
	msg := &fakeJetstreamMsg{subject: "payment.captured", data: []byte(`{"providerId":"prv1"}`)}
	it := &fakeMessages{msg: msg}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := NewConsumer(nil, failingNotifyService{}, nil, log)

	// NTF-R03: a transient notification store failure is nacked for JetStream redelivery, not acked/dropped.
	consumer.consume(context.Background(), "CHARGE_EVENTS", it)
	if !msg.nacked || msg.acked {
		t.Fatalf("ack state acked=%v nacked=%v", msg.acked, msg.nacked)
	}
}
