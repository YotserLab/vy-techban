package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// HTTPClient is the shared client for synchronous service-to-service calls:
// explicit timeout, OTel propagation via transport, retries with backoff
// for idempotent methods (GET).
func HTTPClient() *http.Client {
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport),
	}
}

// DoJSON performs an internal JSON call. GET requests retry once after a
// short backoff; other methods fail fast. Returns the decoded body or an
// error carrying the upstream status code.
func DoJSON(ctx context.Context, c *http.Client, method, url string, in, out any) error {
	var lastErr error
	attempts := 1
	if method == http.MethodGet {
		attempts = 2
	}
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
		lastErr = doJSONOnce(ctx, c, method, url, in, out)
		if lastErr == nil {
			return nil
		}
		var ue *UpstreamError
		if errors.As(lastErr, &ue) && ue.Status < 500 {
			return lastErr // client errors are not retried
		}
	}
	return lastErr
}

func doJSONOnce(ctx context.Context, c *http.Client, method, url string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &UpstreamError{Status: resp.StatusCode, URL: url, Body: string(msg)}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// UpstreamError reports a non-2xx response from a sibling service.
type UpstreamError struct {
	Status int
	URL    string
	Body   string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("upstream %s returned %d: %s", e.URL, e.Status, e.Body)
}
