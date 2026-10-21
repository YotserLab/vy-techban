// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/person-service/internal/domain"
)

// Store persists directory entities in the person database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreatePerson(ctx context.Context, p *domain.Person) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO persons (id, provider_id, partner_id, kind, name, document, email, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.ProviderID, nullIfEmpty(p.PartnerID), p.Kind, p.Name, p.Document,
		nullIfEmpty(p.Email), p.Status, p.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "person.person.created", map[string]any{
		"providerId": p.ProviderID, "partnerId": p.PartnerID, "personId": p.ID,
		"kind": p.Kind, "name": p.Name, "document": p.Document,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetPerson(ctx context.Context, providerID, id string) (*domain.Person, error) {
	var p domain.Person
	var partnerID, email sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, provider_id, partner_id, kind, name, document, email, status, created_at
		 FROM persons WHERE provider_id = $1 AND id = $2`, providerID, id).
		Scan(&p.ID, &p.ProviderID, &partnerID, &p.Kind, &p.Name, &p.Document, &email, &p.Status, &p.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	p.PartnerID, p.Email = partnerID.String, email.String
	return &p, err
}

func (s *Store) ListPersons(ctx context.Context, providerID, q string) ([]domain.Person, error) {
	query := `SELECT id, provider_id, partner_id, kind, name, document, email, status, created_at
		 FROM persons WHERE provider_id = $1`
	args := []any{providerID}
	if q != "" {
		query += ` AND (LOWER(name) LIKE $2 OR LOWER(document) LIKE $2)`
		args = append(args, "%"+strings.ToLower(q)+"%")
	}
	query += " ORDER BY created_at DESC, id DESC"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Person
	for rows.Next() {
		var p domain.Person
		var partnerID, email sql.NullString
		if err := rows.Scan(&p.ID, &p.ProviderID, &partnerID, &p.Kind, &p.Name, &p.Document, &email, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.PartnerID, p.Email = partnerID.String, email.String
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateRelationship(ctx context.Context, providerID string, r *domain.Relationship) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO person_relationships (id, provider_id, person_id, related_id, kind, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6)`,
		r.ID, providerID, r.PersonID, r.RelatedID, r.Kind, r.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "person.relationship.created", map[string]any{
		"providerId": providerID, "relationshipId": r.ID,
		"personId": r.PersonID, "relatedId": r.RelatedID, "kind": r.Kind,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListRelationships(ctx context.Context, providerID, personID string) ([]domain.Relationship, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, person_id, related_id, kind, created_at
		 FROM person_relationships
		 WHERE provider_id = $1 AND (person_id = $2 OR related_id = $2)
		 ORDER BY created_at`, providerID, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Relationship
	for rows.Next() {
		var r domain.Relationship
		if err := rows.Scan(&r.ID, &r.PersonID, &r.RelatedID, &r.Kind, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// isUniqueViolation detects Postgres SQLSTATE 23505 without importing pgx
// error types (database/sql is the chosen surface).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}
