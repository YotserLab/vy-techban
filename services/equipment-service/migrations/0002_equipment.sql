-- Equipment bounded context: physical assets and POS/SmartPOS
-- terminals, tenant-scoped. Captures live in charge-service.
CREATE TABLE IF NOT EXISTS assets (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    kind TEXT NOT NULL,
    serial TEXT NOT NULL,
    model TEXT,
    status TEXT NOT NULL DEFAULT 'stock',
    assigned_to TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (provider_id, serial)
);

CREATE TABLE IF NOT EXISTS terminals (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    asset_id TEXT REFERENCES assets(id),
    label TEXT NOT NULL,
    capabilities TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'registered',
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, label)
);
