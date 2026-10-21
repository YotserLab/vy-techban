-- Persons: customer directory (PF/PJ) scoped by provider tenant.
-- persons.provider_id/partner_id reference provider-service entities
-- logically; cross-service references cannot be FKs (database-per-service).
CREATE TABLE IF NOT EXISTS persons (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    partner_id TEXT,
    kind TEXT NOT NULL,
    name TEXT NOT NULL,
    document TEXT NOT NULL,
    email TEXT,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TEXT NOT NULL,
    UNIQUE (provider_id, document)
);

-- person_relationships: links between persons of the same tenant
-- (socio, procurador, representante legal...). Bidirectional reads.
CREATE TABLE IF NOT EXISTS person_relationships (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL,
    person_id TEXT NOT NULL REFERENCES persons(id),
    related_id TEXT NOT NULL REFERENCES persons(id),
    kind TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_person_relationships_provider_person
    ON person_relationships (provider_id, person_id);
