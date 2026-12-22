package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// RunHTTP serves handler on addr until ctx is cancelled, then drains
// gracefully. Timeouts are production-oriented defaults; override per
// service only with justification.
func RunHTTP(ctx context.Context, addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           otelhttp.NewHandler(handler, "http.request"),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", addr)
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	select {
	case <-ctx.Done():
		// EDG-R10: drain budget stays well below the orchestrator kill
		// grace so NATS/DB/telemetry cleanup still has time to run.
		budget, err := time.ParseDuration(Env("HTTP_SHUTDOWN_TIMEOUT", "3s"))
		if err != nil || budget <= 0 {
			budget = 3 * time.Second
		}
		shCtx, cancel := context.WithTimeout(context.Background(), budget)
		defer cancel()
		log.Info("shutting down")
		return srv.Shutdown(shCtx)
	case err := <-errCh:
		return err
	}
}
