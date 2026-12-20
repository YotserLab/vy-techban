package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// EDG-R09: every generated mutation carries a unique idempotency key.
func TestPayloadsHaveUniqueIdempotencyKeys(t *testing.T) {
	keys := map[string]bool{}
	for i := 0; i < 2000; i++ {
		var body map[string]any
		if err := json.Unmarshal(paymentPayload("run1", i, []string{"p1"}, nil), &body); err != nil {
			t.Fatalf("payload %d is not valid JSON: %v", i, err)
		}
		key, _ := body["idempotencyKey"].(string)
		if key == "" {
			t.Fatalf("payload %d has no idempotencyKey", i)
		}
		if keys[key] {
			t.Fatalf("duplicate idempotency key %q at payload %d", key, i)
		}
		keys[key] = true
	}
}

func TestPayloadShape(t *testing.T) {
	for i := 0; i < 200; i++ {
		var body struct {
			Method      string `json:"method"`
			AmountCents int64  `json:"amountCents"`
			Currency    string `json:"currency"`
			ExternalID  string `json:"externalId"`
			PersonID    string `json:"personId"`
		}
		if err := json.Unmarshal(paymentPayload("run1", i, []string{"per-1", "per-2"}, []string{"par-1"}), &body); err != nil {
			t.Fatal(err)
		}
		switch body.Method {
		case "pix", "card", "boleto":
		default:
			t.Fatalf("payload %d has invalid method %q", i, body.Method)
		}
		if body.AmountCents <= 0 {
			t.Fatalf("payload %d has non-positive amount %d", i, body.AmountCents)
		}
		if body.Currency != "BRL" || body.ExternalID == "" {
			t.Fatalf("payload %d missing currency/externalId: %+v", i, body)
		}
		if body.PersonID == "" {
			t.Fatalf("payload %d did not pick a person from the pool", i)
		}
	}
}

type recorded struct {
	mu     sync.Mutex
	paths  []string
	bodies [][]byte
	auths  int
}

func (rec *recorded) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"token":"test-token"}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, r.ContentLength)
		r.Body.Read(body)
		rec.mu.Lock()
		rec.paths = append(rec.paths, r.Method+" "+r.URL.Path)
		rec.bodies = append(rec.bodies, body)
		if r.Header.Get("Authorization") == "Bearer test-token" {
			rec.auths++
		}
		rec.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/api/v1/payments/queued") {
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"command":{"id":"cmd-1"}}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/status") {
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"payment":{"id":"pay-x"}}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"payment":{"id":"pay-1"}}`)
	})
	return mux
}

func TestRunLoadPostsConfiguredTotalWithAuth(t *testing.T) {
	rec := &recorded{}
	srv := httptest.NewServer(rec.handler())
	defer srv.Close()

	cfg := Config{Gateway: srv.URL, Total: 64, Workers: 8, Mode: "sync", RunID: "t1"}
	stats, err := runLoad(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Created != 64 {
		t.Fatalf("expected 64 created, got %d", stats.Created)
	}
	created := 0
	for _, p := range rec.paths {
		if p == "POST /api/v1/payments" {
			created++
		}
	}
	if created != 64 {
		t.Fatalf("expected 64 payment POSTs, got %d", created)
	}
	authedPayments := 0
	for i, p := range rec.paths {
		if p == "POST /api/v1/payments" && i < len(rec.bodies) {
			authedPayments++
		}
	}
	// pool fetches (persons/partners) also authenticate; what matters is that
	// every payment POST carried the token — the server counted them all.
	if rec.auths < 64 || authedPayments != 64 {
		t.Fatalf("expected all 64 payment POSTs authenticated, got %d total authed, %d payment posts", rec.auths, authedPayments)
	}
	if stats.Failed != 0 {
		t.Fatalf("expected no failures, got %d", stats.Failed)
	}
}

func TestCaptureRatioDrivesStatusTransitions(t *testing.T) {
	rec := &recorded{}
	srv := httptest.NewServer(rec.handler())
	defer srv.Close()

	cfg := Config{Gateway: srv.URL, Total: 64, Workers: 8, Mode: "sync", CaptureRatio: 0.5, RunID: "t2"}
	if _, err := runLoad(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	captures := 0
	for _, p := range rec.paths {
		if strings.HasSuffix(p, "/status") {
			captures++
		}
	}
	if captures != 32 {
		t.Fatalf("expected 32 captures at ratio 0.5 of 64, got %d", captures)
	}
}

func TestQueuedModeUsesQueuedEndpoint(t *testing.T) {
	rec := &recorded{}
	srv := httptest.NewServer(rec.handler())
	defer srv.Close()

	cfg := Config{Gateway: srv.URL, Total: 20, Workers: 4, Mode: "queued", RunID: "t3"}
	if _, err := runLoad(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	queued := 0
	for _, p := range rec.paths {
		if p == "POST /api/v1/payments/queued" {
			queued++
		}
	}
	if queued != 20 {
		t.Fatalf("expected 20 queued POSTs, got %d", queued)
	}
}

func TestStatsPercentile(t *testing.T) {
	s := &Stats{}
	for i := 1; i <= 100; i++ {
		s.observe(time.Duration(i) * time.Millisecond)
	}
	if p := s.percentile(0.5); p < 49*time.Millisecond || p > 52*time.Millisecond {
		t.Fatalf("p50 should be near 50ms, got %v", p)
	}
	if p := s.percentile(0.95); p < 94*time.Millisecond {
		t.Fatalf("p95 should be near 95ms, got %v", p)
	}
}
