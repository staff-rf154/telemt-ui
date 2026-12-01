package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// AuditFilter selects audit rows.
type AuditFilter struct {
	Action string
	Actor  string
	Target string
	From   *time.Time
	To     *time.Time
	Limit  int
	Offset int
}

// ListAudit returns audit rows and the total count.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEvent, int64, error) {
	var where []string
	var args []any
	if f.Action != "" {
		where = append(where, `action LIKE ?`)
		args = append(args, "%"+f.Action+"%")
	}
	if f.Actor != "" {
		where = append(where, `(actor_username LIKE ? OR actor_id = ?)`)
		args = append(args, "%"+f.Actor+"%", f.Actor)
	}
	if f.Target != "" {
		where = append(where, `target = ?`)
		args = append(args, f.Target)
	}
	if f.From != nil {
		where = append(where, `ts >= ?`)
		args = append(args, f.From.UTC().Unix())
	}
	if f.To != nil {
		where = append(where, `ts <= ?`)
		args = append(args, f.To.UTC().Unix())
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	q := `SELECT id, ts, COALESCE(actor_id, ''), COALESCE(actor_username, ''), COALESCE(actor_ip, ''),
	             COALESCE(actor_country, ''), action, COALESCE(target, ''), COALESCE(details, '')
	      FROM audit_events` + whereSQL + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	qargs := append(append([]any{}, args...), limit, f.Offset)
	rows, err := s.reader.QueryContext(ctx, q, qargs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []AuditEvent
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.TS, &e.ActorID, &e.ActorUsername, &e.ActorIP, &e.ActorCountry, &e.Action, &e.Target, &e.Details); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// RiskThreshold is a configurable risk threshold.
type RiskThreshold struct {
	ID        string
	Name      string
	Value     float64
	UpdatedAt time.Time
}

// ListRiskThresholds returns thresholds.
func (s *Store) ListRiskThresholds(ctx context.Context) ([]RiskThreshold, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, name, value, updated_at FROM risk_thresholds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RiskThreshold
	for rows.Next() {
		var (
			t   RiskThreshold
			upd int64
		)
		if err := rows.Scan(&t.ID, &t.Name, &t.Value, &upd); err != nil {
			return nil, err
		}
		t.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetRiskThreshold upserts a threshold.
func (s *Store) SetRiskThreshold(ctx context.Context, t RiskThreshold) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO risk_thresholds (id, name, value, updated_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET name = excluded.name, value = excluded.value, updated_at = excluded.updated_at`,
			t.ID, t.Name, t.Value, now)
		return err
	})
}

// RiskEvent is a recorded risk signal.
type RiskEvent struct {
	ID          int64
	TS          time.Time
	ClientID    string
	Severity    string
	Reason      string
	IP          string
	CountryCode string
	Details     string
}

// AppendRiskEvent records a risk event.
func (s *Store) AppendRiskEvent(ctx context.Context, e RiskEvent) error {
	now := time.Now().UTC()
	if e.TS.IsZero() {
		e.TS = now
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO risk_events (ts, client_id, severity, reason, ip, country_code, details)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.TS.Unix(), nullString(e.ClientID), e.Severity, e.Reason, nullString(e.IP), nullString(e.CountryCode), nullString(e.Details))
		return err
	})
}

// ListRiskEvents returns recent risk events.
func (s *Store) ListRiskEvents(ctx context.Context, limit, offset int) ([]RiskEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, ts, COALESCE(client_id, ''), severity, reason, COALESCE(ip, ''), COALESCE(country_code, ''), COALESCE(details, '')
		 FROM risk_events ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RiskEvent
	for rows.Next() {
		var (
			e  RiskEvent
			ts int64
		)
		if err := rows.Scan(&e.ID, &ts, &e.ClientID, &e.Severity, &e.Reason, &e.IP, &e.CountryCode, &e.Details); err != nil {
			return nil, err
		}
		e.TS = time.Unix(ts, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountRiskEvents returns the number of risk events.
func (s *Store) CountRiskEvents(ctx context.Context) (int64, error) {
	var n int64
	err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM risk_events`).Scan(&n)
	return n, err
}
