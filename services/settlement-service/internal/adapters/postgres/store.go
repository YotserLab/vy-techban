// Package postgres implements the domain.Store driven port.
// Mutations write the domain event to outbox_events in the same
// transaction; platform.OutboxRelay publishes them to JetStream.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/settlement-service/internal/domain"
)

// Store persists settlement state in the settlement database.
type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

const recCols = `id, provider_id, account_id, payment_id, amount_cents, due_date, status, created_at`

func (s *Store) CreateReceivable(ctx context.Context, r *domain.Receivable) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO receivables (`+recCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		r.ID, r.ProviderID, r.AccountID, nullIfEmpty(r.PaymentID),
		r.AmountCents, r.DueDate, r.Status, r.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "settlement.receivable.created", map[string]any{
		"providerId": r.ProviderID, "receivableId": r.ID, "accountId": r.AccountID,
		"paymentId": r.PaymentID, "amountCents": r.AmountCents, "dueDate": r.DueDate,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListReceivables(ctx context.Context, providerID, status string) ([]domain.Receivable, error) {
	query := `SELECT ` + recCols + ` FROM receivables WHERE provider_id = $1`
	args := []any{providerID}
	if status != "" {
		query += ` AND status = $2`
		args = append(args, status)
	}
	query += " ORDER BY due_date"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReceivables(rows)
}

func (s *Store) DueReceivables(ctx context.Context, providerID, upTo string) ([]domain.Receivable, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+recCols+` FROM receivables WHERE provider_id = $1 AND status = 'scheduled' AND due_date <= $2`,
		providerID, upTo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReceivables(rows)
}

func (s *Store) ClaimReceivable(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE receivables SET status = 'settling' WHERE id = $1 AND status = 'scheduled'`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) SettleReceivable(ctx context.Context, providerID, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE receivables SET status = 'settled' WHERE id = $1 AND status = 'settling'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrInvalidTransition
	}
	if err := platform.InsertOutbox(ctx, tx, "settlement.receivable.settled", map[string]any{
		"providerId": providerID, "receivableId": id,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UnclaimReceivable(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE receivables SET status = 'scheduled' WHERE id = $1 AND status = 'settling'`, id)
	return err
}

func (s *Store) InsertRun(ctx context.Context, run *domain.SettlementRun, actorID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO settlement_runs (id, provider_id, up_to, settled_count, settled_cents, created_by, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		run.ID, run.ProviderID, run.UpTo, run.SettledCount, run.SettledCents,
		nullIfEmpty(actorID), run.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "settlement.run.completed", map[string]any{
		"providerId": run.ProviderID, "runId": run.ID,
		"settledCount": run.SettledCount, "settledCents": run.SettledCents,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListRuns(ctx context.Context, providerID string) ([]domain.SettlementRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, up_to, settled_count, settled_cents, created_at
		 FROM settlement_runs WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SettlementRun
	for rows.Next() {
		var r domain.SettlementRun
		if err := rows.Scan(&r.ID, &r.ProviderID, &r.UpTo,
			&r.SettledCount, &r.SettledCents, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ReceivableStatus(ctx context.Context, providerID, id string) (string, error) {
	var status string
	err := s.db.QueryRowContext(ctx,
		`SELECT status FROM receivables WHERE id = $1 AND provider_id = $2`, id, providerID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	return status, err
}

func (s *Store) InsertAnticipation(ctx context.Context, a *domain.AnticipationRequest) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO anticipation_requests (id, provider_id, receivable_id, requested_cents, fee_bps, net_cents, status, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		a.ID, a.ProviderID, a.ReceivableID, a.RequestedCents, a.FeeBps,
		a.NetCents, a.Status, a.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "settlement.anticipation.simulated", map[string]any{
		"providerId": a.ProviderID, "anticipationId": a.ID, "receivableId": a.ReceivableID,
		"requestedCents": a.RequestedCents, "feeBps": a.FeeBps, "netCents": a.NetCents,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListAnticipations(ctx context.Context, providerID string) ([]domain.AnticipationRequest, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, provider_id, receivable_id, requested_cents, fee_bps, net_cents, status, created_at
		 FROM anticipation_requests WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AnticipationRequest
	for rows.Next() {
		var a domain.AnticipationRequest
		if err := rows.Scan(&a.ID, &a.ProviderID, &a.ReceivableID,
			&a.RequestedCents, &a.FeeBps, &a.NetCents, &a.Status, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) SettledCents(ctx context.Context, providerID string) (int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_cents),0) FROM receivables WHERE provider_id = $1 AND status = 'settled'`,
		providerID).Scan(&total)
	return total, err
}

// PaymentIDsWithReceivable returns the subset of paymentIDs already bound
// to a receivable in this tenant.
func (s *Store) PaymentIDsWithReceivable(ctx context.Context, providerID string, paymentIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(paymentIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT payment_id FROM receivables WHERE provider_id = $1 AND payment_id = ANY($2)`,
		providerID, paymentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) InsertReport(ctx context.Context, rep *domain.ReconciliationReport, providerID, actorID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO reconciliation_reports (id, provider_id, period, captured_cents, settled_cents, divergent_count, details, created_by, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		rep.ID, providerID, nullIfEmpty(rep.Period), rep.CapturedCents,
		rep.SettledCents, rep.DivergentCount, nullIfEmpty(rep.Details),
		nullIfEmpty(actorID), rep.CreatedAt); err != nil {
		return err
	}
	if err := platform.InsertOutbox(ctx, tx, "settlement.reconciliation.completed", map[string]any{
		"providerId": providerID, "reportId": rep.ID,
		"capturedCents": rep.CapturedCents, "settledCents": rep.SettledCents,
		"divergentCount": rep.DivergentCount,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListReports(ctx context.Context, providerID string) ([]domain.ReconciliationReport, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, period, captured_cents, settled_cents, divergent_count, details, created_at
		 FROM reconciliation_reports WHERE provider_id = $1 ORDER BY created_at DESC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ReconciliationReport
	for rows.Next() {
		var r domain.ReconciliationReport
		var period, det sql.NullString
		if err := rows.Scan(&r.ID, &period, &r.CapturedCents, &r.SettledCents,
			&r.DivergentCount, &det, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Period, r.Details = period.String, det.String
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanReceivables(rows *sql.Rows) ([]domain.Receivable, error) {
	var out []domain.Receivable
	for rows.Next() {
		var r domain.Receivable
		var paymentID sql.NullString
		if err := rows.Scan(&r.ID, &r.ProviderID, &r.AccountID, &paymentID,
			&r.AmountCents, &r.DueDate, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.PaymentID = paymentID.String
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
