package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	notifications []Notification
	dispatchAt    string
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateNotification(_ context.Context, n *Notification) error {
	cp := *n
	f.notifications = append(f.notifications, cp)
	return nil
}

func (f *fakeStore) ListNotifications(_ context.Context, providerID string) ([]Notification, error) {
	var out []Notification
	for _, n := range f.notifications {
		if n.ProviderID == providerID {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeStore) DispatchPending(_ context.Context, providerID, at string) (int64, error) {
	f.dispatchAt = at
	var count int64
	for i := range f.notifications {
		if f.notifications[i].ProviderID == providerID && f.notifications[i].Status == "pending" {
			f.notifications[i].Status = "sent"
			f.notifications[i].SentAt = at
			count++
		}
	}
	return count, nil
}

func TestCreateNotificationValidation(t *testing.T) {
	svc := NewService(&fakeStore{})
	ctx := context.Background()
	// NTF-R01: required fields are trimmed and the notification starts pending.
	n, err := svc.CreateNotification(ctx, "prv1", " email ", " ops@example.test ", "Hi", " body ")
	if err != nil {
		t.Fatal(err)
	}
	if n.Channel != "email" || n.Recipient != "ops@example.test" || n.Body != "body" || n.Status != "pending" {
		t.Fatalf("unexpected notification: %+v", n)
	}
	if _, err := svc.CreateNotification(ctx, "prv1", "email", "ops@example.test", "", " "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty body: want ErrInvalidInput, got %v", err)
	}
}

func TestNotifyEventUsesEventChannel(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store)
	// NTF-R02: a tenant event becomes an event-channel notification addressed to the tenant.
	n, err := svc.NotifyEvent(context.Background(), "prv1", "payment.captured", `{"amount":100}`)
	if err != nil {
		t.Fatal(err)
	}
	if n.Channel != "event" || n.Recipient != "prv1" || n.Subject != "domain event: payment.captured" {
		t.Fatalf("unexpected event notification: %+v", n)
	}
}

func TestDispatchPendingIsSandboxAndTenantScoped(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(store)
	ctx := context.Background()
	if _, err := svc.CreateNotification(ctx, "prv1", "email", "a", "", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNotification(ctx, "prv2", "email", "b", "", "two"); err != nil {
		t.Fatal(err)
	}
	// NTF-R04: sandbox dispatch marks only the tenant's pending rows as sent.
	count, err := svc.DispatchPending(ctx, "prv1")
	if err != nil || count != 1 {
		t.Fatalf("dispatch count=%d err=%v", count, err)
	}
	prv1, _ := svc.ListNotifications(ctx, "prv1")
	prv2, _ := svc.ListNotifications(ctx, "prv2")
	if prv1[0].Status != "sent" || prv2[0].Status != "pending" {
		t.Fatalf("tenant dispatch leak: prv1=%+v prv2=%+v", prv1[0], prv2[0])
	}
}
