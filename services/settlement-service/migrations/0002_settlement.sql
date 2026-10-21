-- Settlement bounded context: receivables, settlement runs,
-- anticipation simulations and reconciliation reports.
-- account_id/payment_id are cross-service references (wallet/charge
-- own them) — stored as TEXT, no FK, boundary enforced by callers.
CREATE TABLE IF NOT EXISTS receivables (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    payment_id TEXT,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    due_date TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled','settling','settled')),
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_receivables_due
    ON receivables (provider_id, status, due_date);
CREATE INDEX IF NOT EXISTS idx_receivables_payment
    ON receivables (provider_id, payment_id);

CREATE TABLE IF NOT EXISTS settlement_runs (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    up_to TEXT NOT NULL,
    settled_count INTEGER NOT NULL DEFAULT 0,
    settled_cents BIGINT NOT NULL DEFAULT 0,
    created_by TEXT,
    created_at TEXT NOT NULL
);

-- Anticipations are NEVER executed: status is always 'simulated'.
CREATE TABLE IF NOT EXISTS anticipation_requests (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    receivable_id TEXT NOT NULL REFERENCES receivables(id),
    requested_cents BIGINT NOT NULL CHECK (requested_cents > 0),
    fee_bps BIGINT NOT NULL CHECK (fee_bps BETWEEN 0 AND 10000),
    net_cents BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'simulated',
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS reconciliation_reports (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    period TEXT,
    captured_cents BIGINT NOT NULL,
    settled_cents BIGINT NOT NULL,
    divergent_count INTEGER NOT NULL,
    details TEXT,
    created_by TEXT,
    created_at TEXT NOT NULL
);
