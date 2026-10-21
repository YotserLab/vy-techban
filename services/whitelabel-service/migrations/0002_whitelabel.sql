-- Whitelabel bounded context: versioned settings (brand/locale/catalog/
-- config), provider reference catalogs and maintenance windows.
CREATE TABLE IF NOT EXISTS settings (
    id TEXT PRIMARY KEY,
    owner_kind TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    updated_by TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (owner_kind, owner_id, key)
);

-- setting_history is an append-only audit of every setting change.
CREATE TABLE IF NOT EXISTS setting_history (
    id TEXT PRIMARY KEY,
    setting_id TEXT NOT NULL REFERENCES settings(id),
    owner_kind TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    version INTEGER NOT NULL,
    changed_by TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_setting_history_owner
    ON setting_history (owner_kind, owner_id, key, version DESC);

-- provider_refs: per-tenant reference catalogs (brands, arrangements,
-- banks, acquirers, MCCs).
CREATE TABLE IF NOT EXISTS provider_refs (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    meta TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, kind, code)
);

CREATE TABLE IF NOT EXISTS maintenance_windows (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    title TEXT NOT NULL,
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled',
    created_at TEXT NOT NULL
);
