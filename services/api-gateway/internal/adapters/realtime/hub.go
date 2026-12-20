// Package realtime fans out live domain events from NATS to
// authenticated WebSocket clients, scoped per tenant: a connection
// only receives events whose payload names its provider_id.
package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/nats-io/nats.go"
)

// client is one authenticated WebSocket connection.
type client struct {
	provider string
	send     chan []byte
}

// Hub owns the NATS subscription and the set of live connections.
type Hub struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
	log     *slog.Logger
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{clients: map[*client]struct{}{}, log: log}
}

// Start subscribes to every subject on core NATS. JetStream publishes
// flow through core subjects, so this sees live domain events without
// creating a consumer per stream.
func (h *Hub) Start(ctx context.Context, nc *nats.Conn) error {
	sub, err := nc.Subscribe(">", func(msg *nats.Msg) { h.broadcast(msg) })
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()
	return nil
}

// EDG-R07: realtime fan-out forwards only same-tenant events and drops slow-client messages instead of blocking.
func (h *Hub) broadcast(msg *nats.Msg) {
	var payload struct {
		ProviderID string          `json:"providerId"`
		Data       json.RawMessage `json:"data"`
	}
	raw := msg.Data
	if json.Unmarshal(msg.Data, &payload) != nil || payload.ProviderID == "" {
		// Events may be a bare map; extract providerId from the top level.
		var m map[string]any
		if json.Unmarshal(msg.Data, &m) != nil {
			return
		}
		pid, _ := m["providerId"].(string)
		if pid == "" {
			return
		}
		payload.ProviderID = pid
	}
	env, err := json.Marshal(map[string]any{
		"subject": msg.Subject,
		"event":   json.RawMessage(raw),
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if c.provider != payload.ProviderID {
			continue
		}
		select {
		case c.send <- env:
		default: // slow client: drop rather than block the fan-out
		}
	}
}

// ServeWS upgrades the request and streams events until disconnect.
// The caller has already validated the JWT; providerID scopes events.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, providerID string) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Dev-friendly: the SPA may be served from any local origin.
		// Tighten to known channel origins when a frontend ships.
		OriginPatterns: []string{"*"},
	})
	if err != nil {
		return // Accept writes the error response
	}
	c := &client{provider: providerID, send: make(chan []byte, 64)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go h.pump(ctx, conn, c)

	// Read to detect disconnects and honor pings; payloads are ignored.
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}

func (h *Hub) pump(ctx context.Context, conn *websocket.Conn, c *client) {
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
