package platform

// EDG-R11: relay throughput resolves from explicit fields, then env, then
// throughput-oriented defaults sized above the measured ingestion rate.

import (
	"os"
	"testing"
	"time"
)

func TestOutboxRelayConfigDefaults(t *testing.T) {
	r := &OutboxRelay{}
	batch, interval := r.resolveConfig()
	if batch != 1000 {
		t.Errorf("batch default = %d, want 1000", batch)
	}
	if interval != 250*time.Millisecond {
		t.Errorf("interval default = %v, want 250ms", interval)
	}
}

func TestOutboxRelayConfigFromEnv(t *testing.T) {
	os.Setenv("OUTBOX_BATCH_SIZE", "200")
	os.Setenv("OUTBOX_RELAY_INTERVAL", "1s")
	defer os.Unsetenv("OUTBOX_BATCH_SIZE")
	defer os.Unsetenv("OUTBOX_RELAY_INTERVAL")
	r := &OutboxRelay{}
	batch, interval := r.resolveConfig()
	if batch != 200 {
		t.Errorf("batch = %d, want 200", batch)
	}
	if interval != time.Second {
		t.Errorf("interval = %v, want 1s", interval)
	}
}

func TestOutboxRelayConfigExplicitFieldsWin(t *testing.T) {
	os.Setenv("OUTBOX_BATCH_SIZE", "200")
	defer os.Unsetenv("OUTBOX_BATCH_SIZE")
	r := &OutboxRelay{BatchSize: 50, Interval: time.Second}
	batch, interval := r.resolveConfig()
	if batch != 50 {
		t.Errorf("explicit batch = %d, want 50", batch)
	}
	if interval != time.Second {
		t.Errorf("explicit interval = %v, want 1s", interval)
	}
}

func TestOutboxRelayConfigInvalidEnvFallsBack(t *testing.T) {
	os.Setenv("OUTBOX_BATCH_SIZE", "abc")
	os.Setenv("OUTBOX_RELAY_INTERVAL", "lixo")
	defer os.Unsetenv("OUTBOX_BATCH_SIZE")
	defer os.Unsetenv("OUTBOX_RELAY_INTERVAL")
	r := &OutboxRelay{}
	batch, interval := r.resolveConfig()
	if batch != 1000 || interval != 250*time.Millisecond {
		t.Errorf("fallback = (%d, %v), want (1000, 250ms)", batch, interval)
	}
}
