-- Link bounded context: sandbox payment links + link->payment charges.
-- payment_id has NO foreign key: payments live in the charge-service
-- database (one database per service — boundary enforced physically).
CREATE TABLE IF NOT EXISTS payment_links (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    kind TEXT NOT NULL CHECK (kind IN ('static','recurring')),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency TEXT NOT NULL DEFAULT 'BRL',
    description TEXT,
    token TEXT NOT NULL UNIQUE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    max_uses BIGINT,
    uses BIGINT NOT NULL DEFAULT 0,
    expires_at TEXT,
    created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS payment_link_charges (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    link_id TEXT NOT NULL REFERENCES payment_links(id),
    payment_id TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (link_id, payment_id)
);
CREATE INDEX IF NOT EXISTS idx_payment_links_provider
    ON payment_links (provider_id, created_at);
