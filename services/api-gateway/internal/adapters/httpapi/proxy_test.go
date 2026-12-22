package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

const testJWTSecret = "edge-test-secret"

func testToken(t *testing.T) string {
	t.Helper()
	tok, err := platform.MintToken(testJWTSecret, platform.Claims{
		UserID: "u1", ProviderID: "prv1", Role: "provider_admin", SessionID: "s1",
		Scopes: []string{"*"},
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func newTestRouter(t *testing.T, upstreamURL string) *Router {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(map[string]string{"authn": upstreamURL}, testJWTSecret, log)
}

func TestEdgePolicyAndProxyContract(t *testing.T) {
	var sawRequestID string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequestID = r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	router := newTestRouter(t, upstream.URL)

	// EDG-R02: /internal/ is blocked before any upstream route is considered.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/internal/v1/users", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("internal path status=%d", rec.Code)
	}

	// EDG-R03: protected routes fail closed without a valid JWT.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/users", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("protected path without JWT status=%d", rec.Code)
	}

	// EDG-R04: unknown API paths return 404 instead of falling through.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/no-such-family", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unrouted status=%d", rec.Code)
	}

	// EDG-R04: proxied calls carry a request id end to end.
	req := httptest.NewRequest("GET", "/api/v1/users", nil)
	req.Header.Set("Authorization", "Bearer "+testToken(t))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || sawRequestID == "" {
		t.Fatalf("proxy status=%d requestID=%q body=%s", rec.Code, sawRequestID, rec.Body.String())
	}
}

func TestPlatformAndServiceStatus(t *testing.T) {
	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	}))
	defer ready.Close()
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(map[string]string{"authn": ready.URL, "charge": downURL}, testJWTSecret, log)

	// EDG-R05: one unavailable upstream degrades the aggregate platform status.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/platform/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("aggregate status=%d", rec.Code)
	}
	var aggregate struct {
		Status   string            `json:"status"`
		Services map[string]string `json:"services"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &aggregate); err != nil {
		t.Fatal(err)
	}
	if aggregate.Status != "degraded" || aggregate.Services["authn"] != "ready" {
		t.Fatalf("unexpected aggregate: %+v", aggregate)
	}

	// EDG-R06: per-service health requires authentication and reports probe details.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/platform/status/authn", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("service status without JWT=%d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/api/v1/platform/status/authn", nil)
	req.Header.Set("Authorization", "Bearer "+testToken(t))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("service status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["liveness"] == nil || body["readiness"] == nil {
		t.Fatalf("missing health details: %+v", body)
	}
}

func TestCheckoutHeadersAndSandboxForm(t *testing.T) {
	// EDG-R08: public checkout is no-store and uses only token plus sandbox method.
	rec := httptest.NewRecorder()
	Checkout(rec, httptest.NewRequest("GET", "/pay/token-1", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	body := rec.Body.String()
	for _, want := range []string{"/api/v1/pay/", "pix", "boleto", "card"} {
		if !strings.Contains(body, want) {
			t.Fatalf("checkout missing %q", want)
		}
	}
	if strings.Contains(body, "cardNumber") || strings.Contains(body, "cvv") {
		t.Fatal("checkout collects PAN-like fields")
	}
}

func TestProxyUpstreamResponseHeaderTimeout(t *testing.T) {
	// EDG-R12: a hung upstream must not hold gateway goroutines forever —
	// the proxy transport bounds time-to-first-byte of the response.
	t.Setenv("GATEWAY_UPSTREAM_TIMEOUT", "80ms")
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond) // never sends headers in time
	}))
	defer hung.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rt := NewRouter(map[string]string{"person": hung.URL}, testJWTSecret, log)

	start := time.Now()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/persons", nil)
	req.Header.Set("Authorization", "Bearer "+testToken(t))
	rt.ServeHTTP(rec, req)
	el := time.Since(start)

	if el > 300*time.Millisecond {
		t.Errorf("hung upstream held the proxy for %v — timeout not enforced", el)
	}
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
}

func TestUpstreamTimeoutEnvParsing(t *testing.T) {
	t.Setenv("GATEWAY_UPSTREAM_TIMEOUT", "3s")
	if d := upstreamTimeout(); d != 3*time.Second {
		t.Errorf("env = %v, want 3s", d)
	}
	t.Setenv("GATEWAY_UPSTREAM_TIMEOUT", "lixo")
	if d := upstreamTimeout(); d != 10*time.Second {
		t.Errorf("invalid fallback = %v, want 10s", d)
	}
	t.Setenv("GATEWAY_UPSTREAM_TIMEOUT", "")
	if d := upstreamTimeout(); d != 10*time.Second {
		t.Errorf("default = %v, want 10s", d)
	}
}
