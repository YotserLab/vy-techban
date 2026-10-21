-- Initial schema for this bounded context.
-- outbox_events is required by platform.OutboxRelay (ADR-003).
CREATE TABLE IF NOT EXISTS outbox_events (
    id TEXT PRIMARY KEY,
    subject TEXT NOT NULL,
    payload TEXT NOT NULL,
    published_at TEXT,
    created_at TEXT NOT NULL
);
