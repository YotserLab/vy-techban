-- Benefits bounded context: TechBanPoints (sandbox), plans, marketplace
-- offers and LGPD offer consents. person_id is a cross-service
-- reference — person-service owns it (no FK).
CREATE TABLE IF NOT EXISTS points_accounts (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    person_id TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, person_id)
);
CREATE TABLE IF NOT EXISTS points_entries (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    account_id TEXT NOT NULL REFERENCES points_accounts(id),
    direction TEXT NOT NULL CHECK (direction IN ('earn','redeem','expire')),
    points BIGINT NOT NULL CHECK (points > 0),
    reason TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_points_entries_account
    ON points_entries (account_id, created_at);

CREATE TABLE IF NOT EXISTS plans (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT,
    monthly_cents BIGINT NOT NULL CHECK (monthly_cents >= 0),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, name)
);

CREATE TABLE IF NOT EXISTS marketplace_offers (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_name TEXT NOT NULL,
    title TEXT NOT NULL,
    category TEXT NOT NULL,
    points_cost BIGINT,
    price_cents BIGINT,
    available BOOLEAN NOT NULL DEFAULT TRUE,
    acquisition_source TEXT,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, partner_name, title)
);

CREATE TABLE IF NOT EXISTS offer_consents (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    offer_id TEXT NOT NULL REFERENCES marketplace_offers(id),
    person_id TEXT NOT NULL,
    source TEXT NOT NULL,
    granted BOOLEAN NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_offer_consents_offer
    ON offer_consents (provider_id, offer_id);
