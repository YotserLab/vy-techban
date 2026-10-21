package platform

import (
	"log/slog"
	"os"
)

// NewLogger returns a JSON slog logger tagged with the service name.
// LOG_LEVEL accepts debug|info|warn|error (default info).
func NewLogger(service string) *slog.Logger {
	var level slog.Level
	switch Env("LOG_LEVEL", "info") {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(h).With("service", service)
}
