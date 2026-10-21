// Package platform provides the shared 12-factor foundation every
// vy-techban-ms service is built on: env config, structured logging,
// health/readiness, graceful HTTP shutdown, Postgres and NATS wiring.
package platform

import (
	"os"
	"time"
)

// Env returns the value of the environment variable or def when unset/empty.
func Env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// EnvDuration parses an env var as a duration, falling back to def.
func EnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
