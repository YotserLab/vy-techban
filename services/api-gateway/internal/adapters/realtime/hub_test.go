package realtime

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"
)

func testHub() *Hub {
	return NewHub(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestBroadcastScopesTenantAndDropsSlowClients(t *testing.T) {
	h := testHub()
	tenantA := &client{provider: "prv-a", send: make(chan []byte, 1)}
	tenantB := &client{provider: "prv-b", send: make(chan []byte, 1)}
	slow := &client{provider: "prv-a", send: make(chan []byte, 1)}
	slow.send <- []byte("already-full")
	h.clients[tenantA] = struct{}{}
	h.clients[tenantB] = struct{}{}
	h.clients[slow] = struct{}{}

	// EDG-R07: only same-tenant clients receive the event and a full client channel never blocks fan-out.
	h.broadcast(&nats.Msg{Subject: "payment.captured", Data: []byte(`{"providerId":"prv-a","amount":100}`)})

	select {
	case msg := <-tenantA.send:
		if !strings.Contains(string(msg), "payment.captured") || !strings.Contains(string(msg), "prv-a") {
			t.Fatalf("unexpected tenant envelope: %s", msg)
		}
	default:
		t.Fatal("tenant A did not receive event")
	}
	select {
	case msg := <-tenantB.send:
		t.Fatalf("tenant B received cross-tenant event: %s", msg)
	default:
	}
	if got := len(slow.send); got != 1 {
		t.Fatalf("slow client channel len=%d, want unchanged full channel", got)
	}
}
