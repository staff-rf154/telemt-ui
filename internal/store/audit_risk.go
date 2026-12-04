package store

import (
	"context"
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
