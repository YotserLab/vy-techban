-- Vault bounded context: sandbox tokenization. The PAN is NEVER
-- persisted — only derived metadata (brand, last4) and the token.
CREATE TABLE IF NOT EXISTS card_tokens (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    person_id TEXT,
    token TEXT NOT NULL UNIQUE,
    brand TEXT NOT NULL,
    last4 TEXT NOT NULL,
    exp_month INTEGER,
    exp_year INTEGER,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_card_tokens_provider
    ON card_tokens (provider_id, created_at);
