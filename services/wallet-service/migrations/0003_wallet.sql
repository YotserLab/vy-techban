-- 0003: idempotent ledger postings anchored on payment_id.
-- A posting that names a payment may be retried (settlement credits)
-- without double-crediting the account.
CREATE UNIQUE INDEX IF NOT EXISTS ledger_entries_payment_uniq
    ON ledger_entries (provider_id, payment_id)
    WHERE payment_id IS NOT NULL AND payment_id <> '';
