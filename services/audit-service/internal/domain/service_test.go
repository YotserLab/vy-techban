package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	events map[string]bool
	err    error
}

func newFakeStore() *fakeStore {
	return &fakeStore{events: map[string]bool{}}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) Record(ctx context.Context, e *AuditEvent) error {
	key := e.Stream + ":" + itoa(e.Seq)
	if f.events[key] {
		return ErrConflict
	}
	f.events[key] = true
	return f.err
}
func (f *fakeStore) List(ctx context.Context, providerID, subject string) ([]AuditEvent, error) {
	return nil, nil
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func TestRecordEventDedup(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	if err := svc.RecordEvent(ctx, "prov", "PERSON_EVENTS", "person.created", 1, "{}"); err != nil {
		t.Fatal(err)
	}
	// same stream+seq replayed → silently acknowledged
	if err := svc.RecordEvent(ctx, "prov", "PERSON_EVENTS", "person.created", 1, "{}"); err != nil {
		t.Error("duplicate seq not deduplicated")
	}
	// different seq records
	if err := svc.RecordEvent(ctx, "prov", "PERSON_EVENTS", "person.created", 2, "{}"); err != nil {
		t.Error("new seq rejected")
	}
	// same seq on different stream is distinct
	if err := svc.RecordEvent(ctx, "prov", "WALLET_EVENTS", "wallet.posted", 1, "{}"); err != nil {
		t.Error("cross-stream seq collision")
	}
}

func TestRecordEventValidation(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	for _, c := range []struct {
		stream, subject string
		seq             uint64
	}{
		{"", "s", 1},
		{"S", "", 1},
		{"S", "s", 0},
	} {
		if err := svc.RecordEvent(ctx, "p", c.stream, c.subject, c.seq, "{}"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v: accepted", c)
		}
	}
}
