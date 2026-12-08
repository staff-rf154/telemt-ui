package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// WebhookEndpoint is a configured webhook target.
type WebhookEndpoint struct {
	ID        string
	URL       string
	SecretEnc []byte
	Enabled   bool
	Events    []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListWebhookEndpoints returns all endpoints.
func (s *Store) ListWebhookEndpoints(ctx context.Context) ([]WebhookEndpoint, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, url, secret_enc, enabled, events, created_at, updated_at FROM webhook_endpoints ORDER BY url`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WebhookEndpoint
	for rows.Next() {
		var (
			e       WebhookEndpoint
			secret  []byte
			enabled int
			events  string
			created int64
			updated int64
		)
		if err := rows.Scan(&e.ID, &e.URL, &secret, &enabled, &events, &created, &updated); err != nil {
			return nil, err
		}
		e.SecretEnc = secret
		e.Enabled = enabled != 0
		_ = json.Unmarshal([]byte(events), &e.Events)
		e.CreatedAt = time.Unix(created, 0).UTC()
		e.UpdatedAt = time.Unix(updated, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetWebhookEndpoint returns one endpoint.
func (s *Store) GetWebhookEndpoint(ctx context.Context, id string) (WebhookEndpoint, error) {
	var (
		e       WebhookEndpoint
		secret  []byte
		enabled int
		events  string
		created int64
		updated int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT id, url, secret_enc, enabled, events, created_at, updated_at FROM webhook_endpoints WHERE id = ?`, id).
		Scan(&e.ID, &e.URL, &secret, &enabled, &events, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return WebhookEndpoint{}, ErrNotFound
	}
	if err != nil {
		return WebhookEndpoint{}, err
	}
	e.SecretEnc = secret
	e.Enabled = enabled != 0
	_ = json.Unmarshal([]byte(events), &e.Events)
	e.CreatedAt = time.Unix(created, 0).UTC()
	e.UpdatedAt = time.Unix(updated, 0).UTC()
	return e, nil
}

// UpsertWebhookEndpoint inserts or updates an endpoint.
func (s *Store) UpsertWebhookEndpoint(ctx context.Context, e WebhookEndpoint) (WebhookEndpoint, error) {
	if e.URL == "" {
		return WebhookEndpoint{}, errors.New("store: empty webhook url")
	}
	if e.ID == "" {
		id, err := newID()
		if err != nil {
			return WebhookEndpoint{}, err
		}
		e.ID = id
	}
	events, _ := json.Marshal(e.Events)
	now := time.Now().UTC()
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO webhook_endpoints (id, url, secret_enc, enabled, events, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   url = excluded.url,
			   secret_enc = excluded.secret_enc,
			   enabled = excluded.enabled,
			   events = excluded.events,
			   updated_at = excluded.updated_at`,
			e.ID, e.URL, nullBytes(e.SecretEnc), boolInt(e.Enabled), string(events), now.Unix(), now.Unix())
		return err
	})
	if err != nil {
		return WebhookEndpoint{}, err
	}
	e.UpdatedAt = now
	return e, nil
}

// DeleteWebhookEndpoint removes an endpoint.
func (s *Store) DeleteWebhookEndpoint(ctx context.Context, id string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM webhook_endpoints WHERE id = ?`, id)
		return err
	})
}

// WebhookQueueItem is a pending delivery.
type WebhookQueueItem struct {
	ID            int64
	CreatedAt     time.Time
	URL           string
	Payload       string
	Attempts      int
	NextAttemptAt *time.Time
	Status        string
	LastError     string
}

// EnqueueWebhook queues a delivery.
func (s *Store) EnqueueWebhook(ctx context.Context, url, payload string, next time.Time) (int64, error) {
	var id int64
	now := time.Now().UTC().Unix()
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO webhook_queue (created_at, url, payload, attempts, next_attempt_at, status)
			 VALUES (?, ?, ?, 0, ?, 'pending')`, now, url, payload, next.UTC().Unix())
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	return id, err
}

// ListPendingWebhooks returns due deliveries.
func (s *Store) ListPendingWebhooks(ctx context.Context, now time.Time, limit int) ([]WebhookQueueItem, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, created_at, url, payload, attempts, next_attempt_at, status, COALESCE(last_error, '')
		 FROM webhook_queue WHERE status = 'pending' AND (next_attempt_at IS NULL OR next_attempt_at <= ?)
		 ORDER BY id LIMIT ?`, now.UTC().Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WebhookQueueItem
	for rows.Next() {
		var (
			it      WebhookQueueItem
			created int64
			next    sql.NullInt64
		)
		if err := rows.Scan(&it.ID, &created, &it.URL, &it.Payload, &it.Attempts, &next, &it.Status, &it.LastError); err != nil {
			return nil, err
		}
		it.CreatedAt = time.Unix(created, 0).UTC()
		if next.Valid {
			t := time.Unix(next.Int64, 0).UTC()
			it.NextAttemptAt = &t
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// MarkWebhookAttempt records an attempt.
func (s *Store) MarkWebhookAttempt(ctx context.Context, id int64, status, lastError string, next time.Time) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		var nextVal any
		if status == "pending" {
			nextVal = next.UTC().Unix()
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE webhook_queue SET attempts = attempts + 1, status = ?, last_error = ?, next_attempt_at = ? WHERE id = ?`,
			status, lastError, nextVal, id)
		return err
	})
}

// WebhookLog is one delivery log row.
type WebhookLog struct {
	ID         int64
	TS         time.Time
	URL        string
	Status     string
	HTTPStatus int
	Error      string
	DurationMS int64
}

// AppendWebhookLog records a delivery result.
func (s *Store) AppendWebhookLog(ctx context.Context, l WebhookLog) error {
	if l.TS.IsZero() {
		l.TS = time.Now().UTC()
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO webhook_log (ts, url, status, http_status, error, duration_ms) VALUES (?, ?, ?, ?, ?, ?)`,
			l.TS.Unix(), l.URL, l.Status, l.HTTPStatus, nullString(l.Error), l.DurationMS)
		return err
	})
}

// ListWebhookLog returns recent delivery logs.
func (s *Store) ListWebhookLog(ctx context.Context, limit, offset int) ([]WebhookLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, ts, url, status, COALESCE(http_status, 0), COALESCE(error, ''), COALESCE(duration_ms, 0)
		 FROM webhook_log ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WebhookLog
	for rows.Next() {
		var (
			l  WebhookLog
			ts int64
		)
		if err := rows.Scan(&l.ID, &ts, &l.URL, &l.Status, &l.HTTPStatus, &l.Error, &l.DurationMS); err != nil {
			return nil, err
		}
		l.TS = time.Unix(ts, 0).UTC()
		out = append(out, l)
	}
	return out, rows.Err()
}

// BackupSchedule is the backup configuration.
type BackupSchedule struct {
	Enabled      bool
	IntervalSecs int64
	Keep         int
	UpdatedAt    time.Time
}

// GetBackupSchedule returns the backup schedule.
func (s *Store) GetBackupSchedule(ctx context.Context) (BackupSchedule, error) {
	var (
		b       BackupSchedule
		enabled int
		updated int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT enabled, interval_secs, keep, updated_at FROM backup_schedule WHERE id = 1`).
		Scan(&enabled, &b.IntervalSecs, &b.Keep, &updated)
	if err != nil {
		return BackupSchedule{}, err
	}
	b.Enabled = enabled != 0
	b.UpdatedAt = time.Unix(updated, 0).UTC()
	return b, nil
}

// SetBackupSchedule updates the backup schedule and reschedules the next run
// so that interval changes take effect immediately.
func (s *Store) SetBackupSchedule(ctx context.Context, b BackupSchedule) error {
	now := time.Now().UTC()
	var nextRun any
	if b.Enabled {
		interval := time.Duration(b.IntervalSecs) * time.Second
		if interval <= 0 {
			interval = 24 * time.Hour
		}
		nextRun = now.Add(interval).Unix()
	}
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE backup_schedule SET enabled = ?, interval_secs = ?, keep = ?, updated_at = ? WHERE id = 1`,
			boolInt(b.Enabled), b.IntervalSecs, b.Keep, now.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE backup_status SET next_run_at = ? WHERE id = 1`, nextRun)
		return err
	})
}

// BackupStatus is the last backup state.
type BackupStatus struct {
	LastStartedAt  *time.Time
	LastFinishedAt *time.Time
	LastStatus     string
	LastPath       string
	LastError      string
	NextRunAt      *time.Time
}

// GetBackupStatus returns the last backup state.
func (s *Store) GetBackupStatus(ctx context.Context) (BackupStatus, error) {
	var (
		b                 BackupStatus
		started, finished sql.NullInt64
		next              sql.NullInt64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT last_started_at, last_finished_at, COALESCE(last_status, ''), COALESCE(last_path, ''), COALESCE(last_error, ''), next_run_at
		 FROM backup_status WHERE id = 1`).
		Scan(&started, &finished, &b.LastStatus, &b.LastPath, &b.LastError, &next)
	if err != nil {
		return BackupStatus{}, err
	}
	b.LastStartedAt = nullTimePtr(started)
	b.LastFinishedAt = nullTimePtr(finished)
	b.NextRunAt = nullTimePtr(next)
	return b, nil
}

// SetBackupStatus updates the last backup state.
func (s *Store) SetBackupStatus(ctx context.Context, b BackupStatus) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE backup_status SET last_started_at = ?, last_finished_at = ?, last_status = ?, last_path = ?, last_error = ?, next_run_at = ? WHERE id = 1`,
			nullTime(b.LastStartedAt), nullTime(b.LastFinishedAt), b.LastStatus, nullString(b.LastPath), nullString(b.LastError), nullTime(b.NextRunAt))
		return err
	})
}

// QuotaResetSchedule is the quota reset configuration.
type QuotaResetSchedule struct {
	Enabled      bool
	IntervalSecs int64
	UpdatedAt    time.Time
}

// GetQuotaResetSchedule returns the quota reset schedule.
func (s *Store) GetQuotaResetSchedule(ctx context.Context) (QuotaResetSchedule, error) {
	var (
		q       QuotaResetSchedule
		enabled int
		updated int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT enabled, interval_secs, updated_at FROM quota_reset_schedule WHERE id = 1`).
		Scan(&enabled, &q.IntervalSecs, &updated)
	if err != nil {
		return QuotaResetSchedule{}, err
	}
	q.Enabled = enabled != 0
	q.UpdatedAt = time.Unix(updated, 0).UTC()
	return q, nil
}

// SetQuotaResetSchedule updates the quota reset schedule.
func (s *Store) SetQuotaResetSchedule(ctx context.Context, q QuotaResetSchedule) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE quota_reset_schedule SET enabled = ?, interval_secs = ?, updated_at = ? WHERE id = 1`,
			boolInt(q.Enabled), q.IntervalSecs, now)
		return err
	})
}

// AppendQuotaResetLog records a quota reset.
func (s *Store) AppendQuotaResetLog(ctx context.Context, clientID string, periodStart, periodEnd *time.Time, status, errText string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO quota_reset_log (ts, client_id, period_start, period_end, status, error) VALUES (?, ?, ?, ?, ?, ?)`,
			now, nullString(clientID), nullTime(periodStart), nullTime(periodEnd), status, nullString(errText))
		return err
	})
}

func nullTimePtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}
