-- Wallet bounded context: settlement accounts and the immutable
-- ledger. Entries are append-only; balance is derived (credit-debit).
CREATE TABLE IF NOT EXISTS wallet_accounts (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    person_id TEXT,
    partner_id TEXT,
    kind TEXT NOT NULL DEFAULT 'settlement',
    currency TEXT NOT NULL DEFAULT 'BRL',
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, person_id, kind)
);

CREATE TABLE IF NOT EXISTS ledger_entries (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    account_id TEXT NOT NULL REFERENCES wallet_accounts(id),
    direction TEXT NOT NULL CHECK (direction IN ('credit','debit')),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    reference TEXT,
    payment_id TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledger_account
    ON ledger_entries (account_id, created_at);

-- scheduled_payments: user-scheduled debits against a wallet account
-- (portal feature — lives here because it owns wallet_accounts).
CREATE TABLE IF NOT EXISTS scheduled_payments (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    account_id TEXT NOT NULL REFERENCES wallet_accounts(id),
    beneficiary TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    scheduled_for TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled',
    created_by TEXT,
    created_at TEXT NOT NULL
);
