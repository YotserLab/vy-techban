-- Audit bounded context: immutable event trail. Rows are append-only —
-- the service never updates or deletes them. (stream, seq) is the
-- idempotency key: at-least-once delivery becomes exactly-once storage.
CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    provider_id TEXT,
    stream TEXT NOT NULL,
    seq BIGINT NOT NULL,
    subject TEXT NOT NULL,
    payload TEXT NOT NULL,
    received_at TEXT NOT NULL,
    UNIQUE (stream, seq)
);
CREATE INDEX IF NOT EXISTS idx_audit_events_provider
    ON audit_events (provider_id, received_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_subject
    ON audit_events (subject);
