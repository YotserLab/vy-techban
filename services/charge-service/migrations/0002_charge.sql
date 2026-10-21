-- Charge bounded context: sandbox payments (authorized -> captured|
-- cancelled|failed) and terminal captures. Idempotent by
-- (provider_id, idempotency_key).
CREATE TABLE IF NOT EXISTS payments (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    person_id TEXT,
    method TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BRL',
    status TEXT NOT NULL DEFAULT 'authorized',
    sandbox BOOLEAN NOT NULL DEFAULT TRUE,
    external_id TEXT,
    idempotency_key TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (provider_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS idx_payments_provider_created
    ON payments (provider_id, created_at DESC);

CREATE TABLE IF NOT EXISTS captures (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    terminal_id TEXT,
    payment_id TEXT NOT NULL REFERENCES payments(id),
    channel TEXT NOT NULL,
    idempotency_key TEXT,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, idempotency_key)
);
