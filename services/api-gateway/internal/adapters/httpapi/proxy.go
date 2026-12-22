// Package httpapi is the edge adapter: authentication, routing policy
// enforcement, and reverse proxying to upstream services.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/api-gateway/internal/domain"
)

// Router proxies requests to upstream services according to domain.Routes.
type Router struct {
	upstreams map[string]*upstream
	jwtSecret string
	log       *slog.Logger
	client    *http.Client
}

type upstream struct {
	url   string
	proxy *httputil.ReverseProxy
}

// EDG-R12: upstream calls through the proxy are bounded — a hung or slow
// upstream must not hold gateway goroutines/connections forever. The
// transport bounds time-to-response-headers; total streaming time stays
// unbounded by design (SSE/long responses). Config: GATEWAY_UPSTREAM_TIMEOUT.
func upstreamTimeout() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("GATEWAY_UPSTREAM_TIMEOUT")); err == nil && d > 0 {
		return d
	}
	return 10 * time.Second
}

func upstreamTransport() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = upstreamTimeout()
	return otelhttp.NewTransport(t)
}

// NewRouter builds the edge handler. upstreamURLs maps upstream keys
// (authn, authz, provider...) to base URLs.
func NewRouter(upstreamURLs map[string]string, jwtSecret string, log *slog.Logger) *Router {
	r := &Router{
		upstreams: map[string]*upstream{},
		jwtSecret: jwtSecret,
		log:       log,
		client:    platform.HTTPClient(),
	}
	for key, raw := range upstreamURLs {
		target, err := url.Parse(raw)
		if err != nil || target.Host == "" {
			continue
		}
		p := httputil.NewSingleHostReverseProxy(target)
		p.Transport = upstreamTransport()
		// EDG-R04: upstream transport failure is surfaced as a bad gateway.
		p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
			platform.RespondError(w, http.StatusBadGateway, "upstream unavailable")
		}
		r.upstreams[key] = &upstream{url: raw, proxy: p}
	}
	return r
}

// UpstreamKeys returns the configured upstream names for status fan-out.
func (rt *Router) UpstreamKeys() []string {
	keys := make([]string, 0, len(rt.upstreams))
	for k := range rt.upstreams {
		keys = append(keys, k)
	}
	return keys
}

// ServeHTTP applies edge policy then proxies to the resolved upstream.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// EDG-R02: internal routes are never reachable through the gateway.
	if strings.HasPrefix(path, "/internal/") {
		platform.RespondError(w, http.StatusNotFound, "not found")
		return
	}

	if path == "/api/v1/platform/status" {
		rt.handlePlatformStatus(w, r)
		return
	}

	if strings.HasPrefix(path, "/api/v1/platform/status/") {
		rt.handleServiceStatus(w, r, strings.TrimPrefix(path, "/api/v1/platform/status/"))
		return
	}

	if path == "/api/v1/platform/modules" {
		rt.handlePlatformModules(w, r)
		return
	}

	// EDG-R04: unrouted paths are not exposed through upstream fallbacks.
	route, ok := domain.RouteFor(path)
	if !ok {
		platform.RespondError(w, http.StatusNotFound, "route not found")
		return
	}
	up, ok := rt.upstreams[route.Upstream]
	if !ok {
		platform.RespondError(w, http.StatusBadGateway, "upstream not configured")
		return
	}

	if !domain.PublicAllowed(r.Method, path) {
		if _, err := platform.ParseToken(rt.jwtSecret, bearer(r)); err != nil {
			platform.RespondError(w, http.StatusUnauthorized, "missing or invalid token")
			return
		}
	}

	r.Header.Set("X-Request-Id", requestID(r))
	up.proxy.ServeHTTP(w, r)
}

// handlePlatformModules returns the service catalog as the module
// list the SPA renders — each upstream is a module, marked implemented
// when its /readyz answers. Requires a valid JWT (the SPA sends one).
func (rt *Router) handlePlatformModules(w http.ResponseWriter, r *http.Request) {
	if _, err := platform.ParseToken(rt.jwtSecret, bearer(r)); err != nil {
		platform.RespondError(w, http.StatusUnauthorized, "missing or invalid token")
		return
	}
	keys := rt.UpstreamKeys()
	sort.Strings(keys)
	modules := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		st := "planned"
		if rt.probe(r, rt.upstreams[key].url) == "ready" {
			st = "implemented"
		}
		modules = append(modules, map[string]any{
			"id":          key,
			"label":       key,
			"status":      st,
			"description": "microservice",
		})
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"modules": modules})
}

// probe performs a bounded /readyz call and returns the reported status
// ("" on any failure).
func (rt *Router) probe(r *http.Request, base string) string {
	ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/readyz", nil)
	if err != nil {
		return ""
	}
	resp, err := rt.client.Do(req)
	if err != nil {
		return "down"
	}
	defer resp.Body.Close()
	var body struct {
		Status string `json:"status"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return body.Status
}

// EDG-R05: aggregate status probes every upstream readiness endpoint and degrades when any service is not ready.
func (rt *Router) handlePlatformStatus(w http.ResponseWriter, r *http.Request) {
	type result struct {
		name      string
		status    string
		latencyMs int64
	}
	ch := make(chan result, len(rt.upstreams))
	var wg sync.WaitGroup
	for key, up := range rt.upstreams {
		wg.Add(1)
		go func(k, u string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
			defer cancel()
			start := time.Now()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"/readyz", nil)
			if err != nil {
				ch <- result{k, "error", -1}
				return
			}
			resp, err := rt.client.Do(req)
			ms := time.Since(start).Milliseconds()
			if err != nil {
				ch <- result{k, "down", ms}
				return
			}
			defer resp.Body.Close()
			var body struct {
				Status string `json:"status"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			st := body.Status
			if st == "" {
				st = "unknown"
			}
			ch <- result{k, st, ms}
		}(key, up.url)
	}
	wg.Wait()
	close(ch)
	services := map[string]string{}
	health := map[string]map[string]any{}
	overall := "ok"
	for res := range ch {
		services[res.name] = res.status
		health[res.name] = map[string]any{"status": res.status, "latencyMs": res.latencyMs}
		if res.status != "ready" && res.status != "up" && res.status != "ok" {
			overall = "degraded"
		}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"service":  "api-gateway",
		"status":   overall,
		"services": services,
		"health":   health,
		"time":     time.Now().UTC().Format(time.RFC3339),
	})
}

// EDG-R06: per-service status is authenticated and includes liveness, readiness, HTTP status and latency.
func (rt *Router) handleServiceStatus(w http.ResponseWriter, r *http.Request, name string) {
	if _, err := platform.ParseToken(rt.jwtSecret, bearer(r)); err != nil {
		platform.RespondError(w, http.StatusUnauthorized, "missing or invalid token")
		return
	}
	up, ok := rt.upstreams[name]
	if !ok {
		platform.RespondError(w, http.StatusNotFound, "unknown service")
		return
	}
	live, liveMs, liveHTTP := rt.probeBody(r, up.url+"/healthz")
	ready, readyMs, readyHTTP := rt.probeBody(r, up.url+"/readyz")
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"service":   name,
		"upstream":  up.url,
		"liveness":  map[string]any{"http": liveHTTP, "latencyMs": liveMs, "body": live},
		"readiness": map[string]any{"http": readyHTTP, "latencyMs": readyMs, "body": ready},
		"time":      time.Now().UTC().Format(time.RFC3339),
	})
}

// probeBody GETs an endpoint and returns its decoded JSON body, the
// latency in ms (-1 on transport error) and the HTTP status code.
func (rt *Router) probeBody(r *http.Request, endpoint string) (map[string]any, int64, int) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, -1, 0
	}
	resp, err := rt.client.Do(req)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return nil, ms, 0
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return body, ms, resp.StatusCode
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		return id
	}
	return platform.NewID()
}
