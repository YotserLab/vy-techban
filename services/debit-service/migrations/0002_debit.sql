-- Debit bounded context: recurring debits charged monthly to a person.
CREATE TABLE IF NOT EXISTS recurring_debits (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    person_id TEXT NOT NULL,
    plan_id TEXT,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    day_of_month INTEGER NOT NULL CHECK (day_of_month BETWEEN 1 AND 28),
    status TEXT NOT NULL DEFAULT 'active',
    next_run TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_recurring_debits_provider_person
    ON recurring_debits (provider_id, person_id);
