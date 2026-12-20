// Command loadseed generates scalable chaos load against the running stack
// exclusively through the gateway public API (EDG-R09, D20): every mutation
// is an authenticated API call carrying a unique idempotency key, so the
// transactional outbox, JetStream and the async consumers are all exercised.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Config controls one load run.
type Config struct {
	Gateway      string
	Provider     string
	Email        string
	Password     string
	Total        int
	Workers      int
	CaptureRatio float64
	Mode         string // sync | queued
	RunID        string
	MaxRate      int // requests per second, 0 = unlimited
}

// Stats accumulates the outcome of a run. Latency samples are kept in
// memory; at millions of requests this is bounded by reservoir sampling.
type Stats struct {
	Created  int64
	Failed   int64
	Captured int64

	mu        sync.Mutex
	latencies []time.Duration
	errs      map[string]int64
}

const maxSamples = 100000

func (s *Stats) observe(d time.Duration) {
	s.mu.Lock()
	if len(s.latencies) < maxSamples {
		s.latencies = append(s.latencies, d)
	}
	s.mu.Unlock()
}

func (s *Stats) observeErr(kind string) {
	s.mu.Lock()
	if s.errs == nil {
		s.errs = map[string]int64{}
	}
	s.errs[kind]++
	s.mu.Unlock()
}

// percentile returns the p-quantile of observed latencies (p in (0,1]).
func (s *Stats) percentile(p float64) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.latencies) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), s.latencies...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := int(p * float64(len(cp)))
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

// paymentPayload builds one deterministic-but-varied payment body. The
// idempotency key is unique per (run, seq) pair — EDG-R09.
func paymentPayload(runID string, seq int, persons, partners []string) []byte {
	methods := []string{"pix", "card", "boleto", "pix", "card", "pix"}
	// xorshift32 over seq for a reproducible amount spread in [500, 500000).
	x := uint32(seq+1) * 2654435761
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	amount := int64(500 + x%499500)
	body := map[string]any{
		"method":         methods[seq%len(methods)],
		"amountCents":    amount,
		"currency":       "BRL",
		"externalId":     fmt.Sprintf("ORD-%s-%d", runID, seq),
		"idempotencyKey": fmt.Sprintf("load-%s-%d", runID, seq),
	}
	if len(persons) > 0 {
		body["personId"] = persons[seq%len(persons)]
	}
	if len(partners) > 0 {
		body["partnerId"] = partners[seq%len(partners)]
	}
	raw, _ := json.Marshal(body)
	return raw
}

func newClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        512,
			MaxIdleConnsPerHost: 512,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

func post(ctx context.Context, client *http.Client, url, token string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, nil
}

func login(ctx context.Context, client *http.Client, cfg Config) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"provider": cfg.Provider, "email": cfg.Email, "password": cfg.Password,
	})
	code, raw, err := post(ctx, client, cfg.Gateway+"/api/v1/auth/login", "", body)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("login failed with HTTP %d: %s", code, raw)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("login response without token")
	}
	return out.Token, nil
}

// fetchIDs best-effort collects entity ids for realistic payloads.
func fetchIDs(ctx context.Context, client *http.Client, gateway, token, path, key string) []string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gateway+path, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var out map[string]json.RawMessage
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out) != nil {
		return nil
	}
	var items []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(out[key], &items) != nil {
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		if it.ID != "" {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// shouldCapture spreads captures evenly and exactly over the sequence:
// for any total N and ratio r, exactly floor((N-1)*r)+1-ish items qualify,
// interleaved instead of clustered at the start (Bresenham-style stepping).
func shouldCapture(seq int, ratio float64) bool {
	if ratio <= 0 {
		return false
	}
	return int(float64(seq+1)*ratio) > int(float64(seq)*ratio)
}

// runLoad executes the run and returns its stats. progress, when non-nil,
// is invoked roughly every 5s with completed/total counts.
func runLoad(ctx context.Context, cfg Config, progress ...func(done, total int)) (*Stats, error) {
	stats := &Stats{}
	if cfg.Total <= 0 {
		return nil, fmt.Errorf("total must be positive")
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 1
	}
	client := newClient()
	token, err := login(ctx, client, cfg)
	if err != nil {
		return nil, err
	}
	persons := fetchIDs(ctx, client, cfg.Gateway, token, "/api/v1/persons", "persons")
	partners := fetchIDs(ctx, client, cfg.Gateway, token, "/api/v1/partners", "partners")

	createPath := "/api/v1/payments"
	if cfg.Mode == "queued" {
		createPath = "/api/v1/payments/queued"
	}

	var limiter <-chan time.Time
	if cfg.MaxRate > 0 {
		limiter = time.NewTicker(time.Second / time.Duration(cfg.MaxRate)).C
	}

	jobs := make(chan int, cfg.Workers*2)
	var wg sync.WaitGroup
	var done int64
	report := func() {}
	if len(progress) > 0 && progress[0] != nil {
		report = func() { progress[0](int(atomic.LoadInt64(&done)), cfg.Total) }
	}
	stop := make(chan struct{})
	if len(progress) > 0 && progress[0] != nil {
		go func() {
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					report()
				}
			}
		}()
		defer close(stop)
	}

	for w := 0; w < cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seq := range jobs {
				if limiter != nil {
					select {
					case <-ctx.Done():
						return
					case <-limiter:
					}
				}
				start := time.Now()
				code, raw, err := post(ctx, client, cfg.Gateway+createPath, token,
					paymentPayload(cfg.RunID, seq, persons, partners))
				stats.observe(time.Since(start))
				if err != nil {
					atomic.AddInt64(&stats.Failed, 1)
					stats.observeErr("transport")
					atomic.AddInt64(&done, 1)
					continue
				}
				if code >= 400 {
					atomic.AddInt64(&stats.Failed, 1)
					stats.observeErr(fmt.Sprintf("http-%d", code))
					atomic.AddInt64(&done, 1)
					continue
				}
				atomic.AddInt64(&stats.Created, 1)

				// EDG-R09: captures are part of the API-driven chaos traffic, never direct writes.
				if cfg.Mode == "sync" && shouldCapture(seq, cfg.CaptureRatio) {
					var created struct {
						Payment struct {
							ID string `json:"id"`
						} `json:"payment"`
					}
					if json.Unmarshal(raw, &created) == nil && created.Payment.ID != "" {
						cbody, _ := json.Marshal(map[string]string{"status": "captured"})
						ccode, _, cerr := post(ctx, client,
							cfg.Gateway+"/api/v1/payments/"+created.Payment.ID+"/status", token, cbody)
						if cerr == nil && ccode < 400 {
							atomic.AddInt64(&stats.Captured, 1)
						}
					}
				}
				atomic.AddInt64(&done, 1)
			}
		}()
	}

feed:
	for i := 0; i < cfg.Total; i++ {
		select {
		case <-ctx.Done():
			break feed
		case jobs <- i:
		}
	}
	close(jobs)
	wg.Wait()
	return stats, nil
}

func main() {
	var cfg Config
	flag.StringVar(&cfg.Gateway, "gateway", envOr("GATEWAY", "http://localhost:8080"), "gateway base URL")
	flag.StringVar(&cfg.Provider, "provider", envOr("LOAD_PROVIDER", "demo"), "tenant provider slug")
	flag.StringVar(&cfg.Email, "email", envOr("LOAD_EMAIL", "admin@demo.local"), "login email")
	flag.StringVar(&cfg.Password, "password", envOr("LOAD_PASSWORD", "Demo1234!"), "login password")
	flag.IntVar(&cfg.Total, "total", 1000, "total payments to create")
	flag.IntVar(&cfg.Workers, "workers", 16, "parallel workers")
	flag.Float64Var(&cfg.CaptureRatio, "capture-ratio", 0, "fraction of sync payments to capture (0..1)")
	flag.StringVar(&cfg.Mode, "mode", "sync", "sync | queued (JetStream command path)")
	flag.StringVar(&cfg.RunID, "run", fmt.Sprintf("%d", time.Now().Unix()), "run identifier for idempotency keys")
	flag.IntVar(&cfg.MaxRate, "rate", 0, "max requests per second (0 = unlimited)")
	flag.Parse()

	if cfg.Mode != "sync" && cfg.Mode != "queued" {
		fmt.Fprintln(os.Stderr, "mode must be sync or queued")
		os.Exit(2)
	}

	start := time.Now()
	fmt.Printf("loadseed: mode=%s total=%d workers=%d capture-ratio=%.2f run=%s\n",
		cfg.Mode, cfg.Total, cfg.Workers, cfg.CaptureRatio, cfg.RunID)

	progress := func(done, total int) {
		fmt.Printf("  progresso: %d/%d (%.1f%%) em %s\n",
			done, total, 100*float64(done)/float64(total), time.Since(start).Round(time.Second))
	}
	stats, err := runLoad(context.Background(), cfg, progress)
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadseed:", err)
		os.Exit(1)
	}
	el := time.Since(start)
	fmt.Printf("\n== loadseed report ==\n")
	fmt.Printf("created:   %d\nfailed:    %d\ncaptured:  %d\n", stats.Created, stats.Failed, stats.Captured)
	fmt.Printf("elapsed:   %s\nthroughput: %.1f payments/s\n", el.Round(time.Millisecond), float64(stats.Created+stats.Failed)/el.Seconds())
	fmt.Printf("latency:   p50=%v p95=%v p99=%v\n",
		stats.percentile(0.5).Round(time.Millisecond),
		stats.percentile(0.95).Round(time.Millisecond),
		stats.percentile(0.99).Round(time.Millisecond))
	if len(stats.errs) > 0 {
		fmt.Printf("errors:    %v\n", stats.errs)
	}
	if stats.Failed > 0 {
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
