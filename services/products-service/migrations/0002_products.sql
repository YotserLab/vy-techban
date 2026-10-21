-- Products bounded context: sandbox product contracts (insurance,
-- capitalization, credit). person_id is a cross-service reference —
-- person-service owns it (no FK).
CREATE TABLE IF NOT EXISTS product_contracts (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('insurance','capitalization','credit')),
    person_id TEXT,
    external_ref TEXT,
    status TEXT NOT NULL DEFAULT 'quoted' CHECK (status IN ('quoted','active','cancelled')),
    premium_cents BIGINT CHECK (premium_cents >= 0),
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_product_contracts_provider
    ON product_contracts (provider_id, kind, created_at);
