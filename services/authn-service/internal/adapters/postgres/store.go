// Package postgres implements the domain.Store driven port.
package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/domain"
)

// Store persists identity entities in the authn database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// ---------- users ----------

func (s *Store) CreateUser(ctx context.Context, u *domain.User) error {
	var partner *string
	if u.PartnerID != "" {
		partner = &u.PartnerID
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, provider_id, partner_id, email, name, password_hash, role, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		u.ID, u.ProviderID, partner, u.Email, u.Name, u.PasswordHash, u.Role, u.Status, u.CreatedAt)
	if isUniqueViolation(err) {
		return domain.ErrConflict
	}
	return err
}

func scanUser(row interface{ Scan(...any) error }) (*domain.User, error) {
	var u domain.User
	var partner sql.NullString
	err := row.Scan(&u.ID, &u.ProviderID, &partner, &u.Email, &u.Name,
		&u.PasswordHash, &u.Role, &u.Status, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.PartnerID = partner.String
	return &u, nil
}

const userCols = `id, provider_id, partner_id, email, name, password_hash, role, status, created_at`

func (s *Store) GetUserByEmail(ctx context.Context, providerID, email string) (*domain.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE provider_id = $1 AND email = $2`, providerID, email))
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (s *Store) GetUser(ctx context.Context, id string) (*domain.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM users WHERE id = $1`, id))
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (s *Store) ListUsers(ctx context.Context, providerID, q string) ([]domain.User, error) {
	query := `SELECT ` + userCols + ` FROM users WHERE provider_id = $1`
	args := []any{providerID}
	if q != "" {
		query += ` AND (name ILIKE $2 ESCAPE '\' OR email ILIKE $2 ESCAPE '\')`
		args = append(args, likePattern(q))
	}
	query += ` ORDER BY created_at DESC LIMIT 500`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		var u domain.User
		var partner sql.NullString
		if err := rows.Scan(&u.ID, &u.ProviderID, &partner, &u.Email, &u.Name,
			&u.PasswordHash, &u.Role, &u.Status, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.PartnerID = partner.String
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetUserStatus(ctx context.Context, providerID, id, status string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET status = $1 WHERE provider_id = $2 AND id = $3`, status, providerID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ---------- sessions ----------

func (s *Store) CreateSession(ctx context.Context, userID, token string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, expires_at, created_at) VALUES ($1,$2,$3,$4)`,
		token, userID, expiresAt.UTC().Format(time.RFC3339), nowRFC3339())
	return err
}

// GetSessionUser joins a live session to its user; expired or deleted
// sessions return ErrNotFound.
func (s *Store) GetSessionUser(ctx context.Context, token string) (*domain.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userCols+` FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token = $1 AND s.expires_at > $2`, token, nowRFC3339()))
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = $1`, token)
	return err
}

func (s *Store) DeleteSessionsByUser(ctx context.Context, providerID, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id IN
		 (SELECT id FROM users WHERE provider_id = $1 AND id = $2)`, providerID, userID)
	return err
}

// ---------- MFA ----------

func (s *Store) GetMFA(ctx context.Context, userID string) (string, bool, error) {
	var secret string
	var enabled bool
	err := s.db.QueryRowContext(ctx,
		`SELECT secret, enabled FROM user_mfa WHERE user_id = $1`, userID).Scan(&secret, &enabled)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return secret, enabled, err
}

func (s *Store) SetMFA(ctx context.Context, userID, secret string, enabled bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_mfa (user_id, secret, enabled, created_at) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (user_id) DO UPDATE SET secret = $2, enabled = $3`,
		userID, secret, enabled, nowRFC3339())
	return err
}

// ---------- invites ----------

func scanInvite(row interface{ Scan(...any) error }) (*domain.Invite, error) {
	var in domain.Invite
	var acceptedAt, createdBy sql.NullString
	err := row.Scan(&in.ID, &in.ProviderID, &in.Email, &in.Role, &in.Token,
		&in.Status, &in.ExpiresAt, &acceptedAt, &createdBy, &in.CreatedAt)
	if err != nil {
		return nil, err
	}
	in.AcceptedAt, in.CreatedBy = acceptedAt.String, createdBy.String
	return &in, nil
}

const inviteCols = `id, provider_id, email, role, token, status, expires_at, accepted_at, created_by, created_at`

func (s *Store) CreateInvite(ctx context.Context, in *domain.Invite) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_invites (`+inviteCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		in.ID, in.ProviderID, in.Email, in.Role, in.Token, in.Status,
		in.ExpiresAt, nil, in.CreatedBy, in.CreatedAt)
	if isUniqueViolation(err) {
		return domain.ErrConflict
	}
	return err
}

func (s *Store) PendingInvite(ctx context.Context, providerID, email string) (*domain.Invite, error) {
	in, err := scanInvite(s.db.QueryRowContext(ctx,
		`SELECT `+inviteCols+` FROM user_invites
		 WHERE provider_id = $1 AND email = $2 AND status = 'pending'`, providerID, email))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return in, err
}

func (s *Store) ListInvites(ctx context.Context, providerID string) ([]domain.Invite, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+inviteCols+` FROM user_invites WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Invite
	for rows.Next() {
		var in domain.Invite
		var acceptedAt, createdBy sql.NullString
		if err := rows.Scan(&in.ID, &in.ProviderID, &in.Email, &in.Role, &in.Token,
			&in.Status, &in.ExpiresAt, &acceptedAt, &createdBy, &in.CreatedAt); err != nil {
			return nil, err
		}
		in.AcceptedAt, in.CreatedBy = acceptedAt.String, createdBy.String
		out = append(out, in)
	}
	return out, rows.Err()
}

func (s *Store) GetInviteByToken(ctx context.Context, token string) (*domain.Invite, error) {
	in, err := scanInvite(s.db.QueryRowContext(ctx,
		`SELECT `+inviteCols+` FROM user_invites WHERE token = $1`, token))
	if err == sql.ErrNoRows {
		return nil, domain.ErrNotFound
	}
	return in, err
}

func (s *Store) RevokeInvite(ctx context.Context, providerID, id string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE user_invites SET status = 'revoked'
		 WHERE provider_id = $1 AND id = $2 AND status = 'pending'`, providerID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) ExpireInvite(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE user_invites SET status = 'expired' WHERE id = $1`, id)
	return err
}

// AcceptInviteTx consumes the invite and inserts the user atomically.
func (s *Store) AcceptInviteTx(ctx context.Context, inviteID string, u *domain.User) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE user_invites SET status = 'accepted', accepted_at = $1
		 WHERE id = $2 AND status = 'pending'`, nowRFC3339(), inviteID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrInviteInvalid
	}
	var partner *string
	if u.PartnerID != "" {
		partner = &u.PartnerID
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, provider_id, partner_id, email, name, password_hash, role, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		u.ID, u.ProviderID, partner, u.Email, u.Name, u.PasswordHash, u.Role, u.Status, u.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict
		}
		return err
	}
	return tx.Commit()
}

// likePattern escapes LIKE metacharacters (monolith rule, Postgres-safe).
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}
