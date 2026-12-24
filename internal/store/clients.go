package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ClientLimits mirrors per-user telemt limits.
type ClientLimits struct {
	MaxTCPConns      *int64
	MaxUniqueIPs     *int64
	DataQuotaBytes   *int64
	RateLimitUpBPS   *int64
	RateLimitDownBPS *int64
	UpdatedAt        time.Time
}

// ClientQuotaState is the current quota period state.
type ClientQuotaState struct {
	PeriodStart *time.Time
	UsedBytes   int64
	UpdatedAt   time.Time
}

// Client is a telemt user plus UI metadata.
type Client struct {
	ID        string
	Username  string
	SecretEnc []byte
	Enabled   bool
	ADTag     string
	ExpiresAt *time.Time
	Note      string
	CreatedAt time.Time
	UpdatedAt time.Time
	Limits    ClientLimits
	Trusted   []string
	Quota     ClientQuotaState

	FirstSeenAt  *time.Time
	LastSeenAt   *time.Time
	LastIP       string
	CountryCode  string
	CountryName  string
	Operator     string
	UniqueIPs    int
	TrafficToday int64
	TrafficTotal int64
}

// ClientFilter selects clients for ListClients.
type ClientFilter struct {
	Search  string
	Enabled *bool
	Sort    string
	Order   string
	Limit   int
	Offset  int
	All     bool
}

// CreateClient inserts a client and its limits/trusted list.
func (s *Store) CreateClient(ctx context.Context, c Client) (Client, error) {
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return Client{}, errors.New("store: empty client username")
	}
	if c.ID == "" {
		id, err := newID()
		if err != nil {
			return Client{}, err
		}
		c.ID = id
	}
	now := time.Now().UTC()
	c.CreatedAt, c.UpdatedAt = now, now
	c.Limits.UpdatedAt = now
	c.Quota.UpdatedAt = now
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO clients (id, username, secret_enc, enabled, ad_tag, expires_at, created_at, updated_at, note)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.Username, nullBytes(c.SecretEnc), boolInt(c.Enabled), nullString(c.ADTag), nullTime(c.ExpiresAt), now.Unix(), now.Unix(), nullString(c.Note))
		if err != nil {
			return err
		}
		if err := upsertLimits(ctx, tx, c.ID, c.Limits, now); err != nil {
			return err
		}
		if err := replaceTrusted(ctx, tx, c.ID, c.Trusted); err != nil {
			return err
		}
		return upsertQuota(ctx, tx, c.ID, c.Quota, now)
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Client{}, ErrUserExists
		}
		return Client{}, err
	}
	return c, nil
}

// UpdateClient updates an existing client and replaces limits/trusted.
func (s *Store) UpdateClient(ctx context.Context, c Client) (Client, error) {
	if c.ID == "" {
		return Client{}, errors.New("store: empty client id")
	}
	now := time.Now().UTC()
	c.UpdatedAt = now
	c.Limits.UpdatedAt = now
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE clients SET username = ?, secret_enc = ?, enabled = ?, ad_tag = ?, expires_at = ?, updated_at = ?, note = ?
			 WHERE id = ?`,
			c.Username, nullBytes(c.SecretEnc), boolInt(c.Enabled), nullString(c.ADTag), nullTime(c.ExpiresAt), now.Unix(), nullString(c.Note), c.ID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		if err := upsertLimits(ctx, tx, c.ID, c.Limits, now); err != nil {
			return err
		}
		return replaceTrusted(ctx, tx, c.ID, c.Trusted)
	})
	if err != nil {
		return Client{}, err
	}
	return c, nil
}

// SaveClient upserts by username.
func (s *Store) SaveClient(ctx context.Context, c Client) (Client, error) {
	existing, err := s.GetClientByUsername(ctx, c.Username)
	if err == nil {
		c.ID = existing.ID
		c.CreatedAt = existing.CreatedAt
		if c.SecretEnc == nil {
			c.SecretEnc = existing.SecretEnc
		}
		return s.UpdateClient(ctx, c)
	}
	if !errors.Is(err, ErrNotFound) {
		return Client{}, err
	}
	return s.CreateClient(ctx, c)
}

// GetClient loads a client by ID.
func (s *Store) GetClient(ctx context.Context, id string) (Client, error) {
	return s.getClient(ctx, `c.id = ?`, id)
}

// GetClientByUsername loads a client by username.
func (s *Store) GetClientByUsername(ctx context.Context, username string) (Client, error) {
	return s.getClient(ctx, `c.username = ?`, username)
}

func (s *Store) getClient(ctx context.Context, where string, arg any) (Client, error) {
	row := s.reader.QueryRowContext(ctx, clientSelect+` WHERE `+where, arg)
	c, err := scanClient(row)
	if err != nil {
		return Client{}, err
	}
	trusted, err := s.listTrusted(ctx, c.ID)
	if err != nil {
		return Client{}, err
	}
	c.Trusted = trusted
	return c, nil
}

const clientSelect = `SELECT c.id, c.username, c.secret_enc, c.enabled, c.ad_tag, c.expires_at,
       c.created_at, c.updated_at, c.note,
       l.max_tcp_conns, l.max_unique_ips, l.data_quota_bytes, l.rate_limit_up_bps, l.rate_limit_down_bps, l.updated_at,
       q.period_start, q.used_bytes, q.updated_at,
       (SELECT MIN(first_seen) FROM ip_history WHERE client_id = c.id) AS first_seen,
       (SELECT MAX(last_seen) FROM ip_history WHERE client_id = c.id) AS last_seen,
       (SELECT ip FROM ip_history WHERE client_id = c.id ORDER BY last_seen DESC LIMIT 1) AS last_ip,
       (SELECT country_code FROM ip_history WHERE client_id = c.id ORDER BY last_seen DESC LIMIT 1) AS last_cc,
       (SELECT country_name FROM ip_history WHERE client_id = c.id ORDER BY last_seen DESC LIMIT 1) AS last_cn,
       (SELECT operator FROM ip_history WHERE client_id = c.id ORDER BY last_seen DESC LIMIT 1) AS last_op,
       (SELECT COUNT(DISTINCT ip) FROM ip_history WHERE client_id = c.id) AS unique_ips,
       (SELECT COALESCE(SUM(td.bytes_in + td.bytes_out), 0) FROM traffic_daily td
         WHERE td.client_id = c.id AND td.day = strftime('%Y-%m-%d', 'now', 'localtime')) AS traffic_today,
       (SELECT COALESCE(SUM(tt.bytes_in + tt.bytes_out), 0) FROM traffic_totals tt
         WHERE tt.client_id = c.id) AS traffic_total
FROM clients c
LEFT JOIN client_limits l ON l.client_id = c.id
LEFT JOIN client_quota_state q ON q.client_id = c.id`

func scanClient(row interface{ Scan(...any) error }) (Client, error) {
	var (
		c          Client
		secret     []byte
		enabled    int
		adTag      sql.NullString
		expires    sql.NullInt64
		created    int64
		updated    int64
		note       sql.NullString
		maxTCP     sql.NullInt64
		maxIPs     sql.NullInt64
		quotaBytes sql.NullInt64
		rateUp     sql.NullInt64
		rateDown   sql.NullInt64
		limitsUpd  sql.NullInt64
		period     sql.NullInt64
		used       sql.NullInt64
		quotaUpd   sql.NullInt64
		firstSeen  sql.NullInt64
		lastSeen   sql.NullInt64
		lastIP     sql.NullString
		lastCC     sql.NullString
		lastCN     sql.NullString
		lastOp     sql.NullString
		uniqueIPs  sql.NullInt64
		today      sql.NullInt64
		total      sql.NullInt64
	)
	err := row.Scan(
		&c.ID, &c.Username, &secret, &enabled, &adTag, &expires, &created, &updated, &note,
		&maxTCP, &maxIPs, &quotaBytes, &rateUp, &rateDown, &limitsUpd,
		&period, &used, &quotaUpd,
		&firstSeen, &lastSeen, &lastIP, &lastCC, &lastCN, &lastOp, &uniqueIPs, &today, &total,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Client{}, ErrNotFound
		}
		return Client{}, err
	}
	c.SecretEnc = secret
	c.Enabled = enabled != 0
	c.ADTag = adTag.String
	c.Note = note.String
	c.CreatedAt = time.Unix(created, 0).UTC()
	c.UpdatedAt = time.Unix(updated, 0).UTC()
	if expires.Valid {
		t := time.Unix(expires.Int64, 0).UTC()
		c.ExpiresAt = &t
	}
	c.Limits = ClientLimits{
		MaxTCPConns:      nullInt64Ptr(maxTCP),
		MaxUniqueIPs:     nullInt64Ptr(maxIPs),
		DataQuotaBytes:   nullInt64Ptr(quotaBytes),
		RateLimitUpBPS:   nullInt64Ptr(rateUp),
		RateLimitDownBPS: nullInt64Ptr(rateDown),
	}
	if limitsUpd.Valid {
		c.Limits.UpdatedAt = time.Unix(limitsUpd.Int64, 0).UTC()
	}
	c.Quota = ClientQuotaState{UsedBytes: used.Int64}
	if period.Valid {
		t := time.Unix(period.Int64, 0).UTC()
		c.Quota.PeriodStart = &t
	}
	if quotaUpd.Valid {
		c.Quota.UpdatedAt = time.Unix(quotaUpd.Int64, 0).UTC()
	}
	if firstSeen.Valid {
		t := time.Unix(firstSeen.Int64, 0).UTC()
		c.FirstSeenAt = &t
	}
	if lastSeen.Valid {
		t := time.Unix(lastSeen.Int64, 0).UTC()
		c.LastSeenAt = &t
	}
	c.LastIP = lastIP.String
	c.CountryCode = lastCC.String
	c.CountryName = lastCN.String
	c.Operator = lastOp.String
	c.UniqueIPs = int(uniqueIPs.Int64)
	c.TrafficToday = today.Int64
	c.TrafficTotal = total.Int64
	return c, nil
}

// ListClients returns clients and the total count.
func (s *Store) ListClients(ctx context.Context, f ClientFilter) ([]Client, int, error) {
	var where []string
	var args []any
	if f.Search != "" {
		where = append(where, `(c.username LIKE ? OR c.note LIKE ?)`)
		like := "%" + f.Search + "%"
		args = append(args, like, like)
	}
	if f.Enabled != nil {
		where = append(where, `c.enabled = ?`)
		args = append(args, boolInt(*f.Enabled))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM clients c`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sortCol := "c.username"
	switch f.Sort {
	case "created_at", "updated_at":
		sortCol = "c." + f.Sort
	case "enabled":
		sortCol = "c.enabled"
	case "last_seen", "traffic_today", "traffic_total", "unique_ips":
		sortCol = f.Sort
	case "quota":
		sortCol = "q.used_bytes"
	}
	order := "ASC"
	if strings.EqualFold(f.Order, "desc") {
		order = "DESC"
	}
	var q string
	var qargs []any
	if f.All {
		q = clientSelect + whereSQL + fmt.Sprintf(" ORDER BY %s %s, c.username ASC", sortCol, order)
		qargs = args
	} else {
		limit := f.Limit
		if limit <= 0 || limit > 500 {
			limit = 100
		}
		offset := f.Offset
		if offset < 0 {
			offset = 0
		}
		q = clientSelect + whereSQL + fmt.Sprintf(" ORDER BY %s %s, c.username ASC LIMIT ? OFFSET ?", sortCol, order)
		qargs = append(append([]any{}, args...), limit, offset)
	}
	rows, err := s.reader.QueryContext(ctx, q, qargs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Client
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ListClientUsernames returns all client usernames.
func (s *Store) ListClientUsernames(ctx context.Context) ([]string, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT username FROM clients ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteClient removes a client.
func (s *Store) DeleteClient(ctx context.Context, id string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM clients WHERE id = ?`, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SetClientSecret updates only the encrypted secret.
func (s *Store) SetClientSecret(ctx context.Context, id string, secretEnc []byte) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE clients SET secret_enc = ?, updated_at = ? WHERE id = ?`, secretEnc, now, id)
		return err
	})
}

// CountClients returns total and enabled client counts.
func (s *Store) CountClients(ctx context.Context) (total, enabled int, err error) {
	err = s.reader.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(CASE WHEN enabled = 1 THEN 1 ELSE 0 END), 0) FROM clients`).
		Scan(&total, &enabled)
	return
}

func (s *Store) listTrusted(ctx context.Context, clientID string) ([]string, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT cidr FROM client_trusted WHERE client_id = ? ORDER BY cidr`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cidr string
		if err := rows.Scan(&cidr); err != nil {
			return nil, err
		}
		out = append(out, cidr)
	}
	return out, rows.Err()
}

func upsertLimits(ctx context.Context, tx *sql.Tx, clientID string, l ClientLimits, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO client_limits (client_id, max_tcp_conns, max_unique_ips, data_quota_bytes, rate_limit_bps, rate_limit_up_bps, rate_limit_down_bps, updated_at)
		 VALUES (?, ?, ?, ?, NULL, ?, ?, ?)
		 ON CONFLICT(client_id) DO UPDATE SET
		   max_tcp_conns = excluded.max_tcp_conns,
		   max_unique_ips = excluded.max_unique_ips,
		   data_quota_bytes = excluded.data_quota_bytes,
		   rate_limit_up_bps = excluded.rate_limit_up_bps,
		   rate_limit_down_bps = excluded.rate_limit_down_bps,
		   updated_at = excluded.updated_at`,
		clientID, nullInt64(l.MaxTCPConns), nullInt64(l.MaxUniqueIPs), nullInt64(l.DataQuotaBytes), nullInt64(l.RateLimitUpBPS), nullInt64(l.RateLimitDownBPS), now.Unix())
	return err
}

func replaceTrusted(ctx context.Context, tx *sql.Tx, clientID string, cidrs []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM client_trusted WHERE client_id = ?`, clientID); err != nil {
		return err
	}
	for _, cidr := range cidrs {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO client_trusted (client_id, cidr) VALUES (?, ?)`, clientID, cidr); err != nil {
			return err
		}
	}
	return nil
}

func upsertQuota(ctx context.Context, tx *sql.Tx, clientID string, q ClientQuotaState, now time.Time) error {
	var period any
	if q.PeriodStart != nil {
		period = q.PeriodStart.UTC().Unix()
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO client_quota_state (client_id, period_start, used_bytes, updated_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(client_id) DO UPDATE SET
		   period_start = excluded.period_start,
		   used_bytes = excluded.used_bytes,
		   updated_at = excluded.updated_at`,
		clientID, period, q.UsedBytes, now.Unix())
	return err
}

func nullInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullInt64Ptr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	x := v.Int64
	return &x
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Unix()
}

// SetClientQuotaState updates quota usage for a client.
func (s *Store) SetClientQuotaState(ctx context.Context, clientID string, used int64, periodStart *time.Time) error {
	if clientID == "" {
		return errors.New("store: empty client id")
	}
	now := time.Now().UTC()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		return upsertQuota(ctx, tx, clientID, ClientQuotaState{PeriodStart: periodStart, UsedBytes: used, UpdatedAt: now}, now)
	})
}
