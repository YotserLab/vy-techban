// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/notification-service/internal/domain"
)

// Store persists notifications in the notification database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) CreateNotification(ctx context.Context, n *domain.Notification) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO notifications (id, provider_id, channel, recipient, subject, body, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		n.ID, n.ProviderID, n.Channel, n.Recipient, nullIfEmpty(n.Subject),
		n.Body, n.Status, n.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "notification.notification.created", map[string]any{
		"providerId": n.ProviderID, "notificationId": n.ID,
		"channel": n.Channel, "recipient": n.Recipient,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListNotifications(ctx context.Context, providerID string) ([]domain.Notification, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, channel, recipient, subject, body, status, created_at, sent_at
		 FROM notifications WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Notification
	for rows.Next() {
		var n domain.Notification
		var subject, sentAt sql.NullString
		if err := rows.Scan(&n.ID, &n.ProviderID, &n.Channel, &n.Recipient,
			&subject, &n.Body, &n.Status, &n.CreatedAt, &sentAt); err != nil {
			return nil, err
		}
		n.Subject, n.SentAt = subject.String, sentAt.String
		out = append(out, n)
	}
	return out, rows.Err()
}

// DispatchPending marks every pending notification of the tenant as
// sent and records the dispatch in the outbox.
func (s *Store) DispatchPending(ctx context.Context, providerID, at string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE notifications SET status = 'sent', dispatched_at = $1, sent_at = $1
		 WHERE provider_id = $2 AND status = 'pending'`, at, providerID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n > 0 {
		if err := platform.InsertOutbox(ctx, tx, "notification.notifications.dispatched", map[string]any{
			"providerId": providerID, "count": n,
		}); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit()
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
