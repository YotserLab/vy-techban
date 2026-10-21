// Package postgres implements the domain.Store driven port.
package postgres

import (
	"context"
	"database/sql"
)

// Store persists this bounded context in its own database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
