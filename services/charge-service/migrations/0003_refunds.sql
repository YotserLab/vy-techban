-- Full sandbox refunds. A payment can have one full refund; idempotency
-- keys make JetStream redelivery safe.
CREATE TABLE IF NOT EXISTS refunds (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    payment_id TEXT NOT NULL REFERENCES payments(id),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    status TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    created_at TEXT NOT NULL,
    processed_at TEXT,
    UNIQUE (provider_id, idempotency_key),
    UNIQUE (provider_id, payment_id)
);
CREATE INDEX IF NOT EXISTS idx_refunds_provider_created
    ON refunds (provider_id, created_at DESC);
