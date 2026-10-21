-- Commercial bounded context: representatives, proposals, tariffs
-- (multilevel, versioned) and CRM leads. All tenant-scoped.
CREATE TABLE IF NOT EXISTS representatives (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    user_id TEXT,
    name TEXT NOT NULL,
    code TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, code)
);

CREATE TABLE IF NOT EXISTS proposals (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    person_id TEXT,
    title TEXT NOT NULL,
    amount_cents BIGINT,
    status TEXT NOT NULL DEFAULT 'draft',
    reason TEXT,
    created_by TEXT,
    decided_by TEXT,
    decided_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_proposals_provider_status
    ON proposals (provider_id, status);

CREATE TABLE IF NOT EXISTS tariffs (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    name TEXT NOT NULL,
    level INTEGER NOT NULL DEFAULT 0,
    percent_bps INTEGER NOT NULL DEFAULT 0,
    fixed_cents INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL DEFAULT 1,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, name, level, version)
);

CREATE TABLE IF NOT EXISTS crm_leads (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    name TEXT NOT NULL,
    region TEXT,
    stage TEXT NOT NULL DEFAULT 'prospect',
    owner_id TEXT,
    notes TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_crm_leads_provider_stage
    ON crm_leads (provider_id, stage);
