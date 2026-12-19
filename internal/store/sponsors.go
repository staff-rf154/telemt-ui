package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrDuplicateSponsor is returned when a sponsor ad_tag already exists.
var ErrDuplicateSponsor = errors.New("store: sponsor ad_tag already exists")

// Sponsor is one sponsor ad_tag entry.
type Sponsor struct {
	ID        string
	Name      string
	ADTag     string
	Channel   string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SponsorSettings is the singleton sponsor configuration.
type SponsorSettings struct {
	Enabled        bool
	IntervalSecs   int64
	GlobalADTag    string
	UseMiddleProxy bool
	ApplyToTelemt  bool
	LastRotatedAt  *time.Time
	UpdatedAt      time.Time
	UpdatedBy      string
}

// SponsorAssignment links a client to the sponsor currently shown to them.
type SponsorAssignment struct {
	ClientID    string
	Username    string
	SponsorID   string
	SponsorName string
	ADTag       string
	AssignedAt  time.Time
	UntilAt     *time.Time
	Active      bool
}

// SponsorImpression is the daily impression counter for a client/sponsor pair.
type SponsorImpression struct {
	Day         string
	SponsorID   string
	SponsorName string
	ClientID    string
	Username    string
	Impressions int64
	FirstSeen   time.Time
	LastSeen    time.Time
}

// SponsorStat is aggregated per-sponsor impression stats.
type SponsorStat struct {
	SponsorID   string
	SponsorName string
	Today       int64
	AllTime     int64
}

// SponsorStats aggregates impression totals.
type SponsorStats struct {
	Today             int64
	AllTime           int64
	ActiveAssignments int64
	EnabledSponsors   int64
	PerSponsor        []SponsorStat
}

// ListSponsors returns all sponsors ordered by name.
func (s *Store) ListSponsors(ctx context.Context) ([]Sponsor, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, name, ad_tag, channel, enabled, created_at, updated_at
		 FROM sponsors ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sponsor
	for rows.Next() {
		sp, err := scanSponsor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// GetSponsor loads a sponsor by ID.
func (s *Store) GetSponsor(ctx context.Context, id string) (Sponsor, error) {
	row := s.reader.QueryRowContext(ctx,
		`SELECT id, name, ad_tag, channel, enabled, created_at, updated_at
		 FROM sponsors WHERE id = ?`, id)
	return scanSponsor(row)
}

func scanSponsor(row interface{ Scan(...any) error }) (Sponsor, error) {
	var (
		sp      Sponsor
		enabled int
		created int64
		updated int64
	)
	err := row.Scan(&sp.ID, &sp.Name, &sp.ADTag, &sp.Channel, &enabled, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Sponsor{}, ErrNotFound
	}
	if err != nil {
		return Sponsor{}, err
	}
	sp.Enabled = enabled != 0
	sp.CreatedAt = time.Unix(created, 0).UTC()
	sp.UpdatedAt = time.Unix(updated, 0).UTC()
	return sp, nil
}

// CreateSponsor inserts a sponsor. Returns ErrDuplicateSponsor on duplicate ad_tag.
func (s *Store) CreateSponsor(ctx context.Context, sp Sponsor) (Sponsor, error) {
	sp.Name = strings.TrimSpace(sp.Name)
	sp.ADTag = strings.TrimSpace(sp.ADTag)
	if sp.Name == "" {
		return Sponsor{}, errors.New("store: empty sponsor name")
	}
	if sp.ADTag == "" {
		return Sponsor{}, errors.New("store: empty sponsor ad_tag")
	}
	if sp.ID == "" {
		id, err := newID()
		if err != nil {
			return Sponsor{}, err
		}
		sp.ID = id
	}
	now := time.Now().UTC()
	sp.CreatedAt, sp.UpdatedAt = now, now
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sponsors (id, name, ad_tag, channel, enabled, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			sp.ID, sp.Name, sp.ADTag, sp.Channel, boolInt(sp.Enabled), now.Unix(), now.Unix())
		return err
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Sponsor{}, ErrDuplicateSponsor
		}
		return Sponsor{}, err
	}
	return sp, nil
}

// UpdateSponsor updates name, ad_tag, channel and enabled state.
func (s *Store) UpdateSponsor(ctx context.Context, sp Sponsor) (Sponsor, error) {
	if sp.ID == "" {
		return Sponsor{}, errors.New("store: empty sponsor id")
	}
	sp.Name = strings.TrimSpace(sp.Name)
	sp.ADTag = strings.TrimSpace(sp.ADTag)
	if sp.Name == "" {
		return Sponsor{}, errors.New("store: empty sponsor name")
	}
	if sp.ADTag == "" {
		return Sponsor{}, errors.New("store: empty sponsor ad_tag")
	}
	now := time.Now().UTC()
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE sponsors SET name = ?, ad_tag = ?, channel = ?, enabled = ?, updated_at = ?
			 WHERE id = ?`,
			sp.Name, sp.ADTag, sp.Channel, boolInt(sp.Enabled), now.Unix(), sp.ID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Sponsor{}, ErrDuplicateSponsor
		}
		return Sponsor{}, err
	}
	sp.UpdatedAt = now
	return sp, nil
}

// DeleteSponsor removes a sponsor; assignments and impressions cascade.
func (s *Store) DeleteSponsor(ctx context.Context, id string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sponsors WHERE id = ?`, id)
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

// GetSponsorSettings returns the singleton sponsor configuration.
func (s *Store) GetSponsorSettings(ctx context.Context) (SponsorSettings, error) {
	var (
		out       SponsorSettings
		enabled   int
		middle    int
		apply     int
		last      sql.NullInt64
		updated   int64
		updatedBy sql.NullString
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT enabled, interval_secs, global_ad_tag, use_middle_proxy, apply_to_telemt,
		        last_rotated_at, updated_at, updated_by
		 FROM sponsor_settings WHERE id = 1`).
		Scan(&enabled, &out.IntervalSecs, &out.GlobalADTag, &middle, &apply, &last, &updated, &updatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return SponsorSettings{IntervalSecs: 86400, ApplyToTelemt: true}, nil
	}
	if err != nil {
		return SponsorSettings{}, err
	}
	out.Enabled = enabled != 0
	out.UseMiddleProxy = middle != 0
	out.ApplyToTelemt = apply != 0
	if last.Valid {
		t := time.Unix(last.Int64, 0).UTC()
		out.LastRotatedAt = &t
	}
	out.UpdatedAt = time.Unix(updated, 0).UTC()
	out.UpdatedBy = updatedBy.String
	return out, nil
}

// SetSponsorSettings upserts the singleton configuration. last_rotated_at is
// preserved and updated separately via SetSponsorLastRotated.
func (s *Store) SetSponsorSettings(ctx context.Context, cfg SponsorSettings, updatedBy string) error {
	if cfg.IntervalSecs <= 0 {
		cfg.IntervalSecs = 86400
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sponsor_settings
			 (id, enabled, interval_secs, global_ad_tag, use_middle_proxy, apply_to_telemt, updated_at, updated_by)
			 VALUES (1, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   enabled = excluded.enabled,
			   interval_secs = excluded.interval_secs,
			   global_ad_tag = excluded.global_ad_tag,
			   use_middle_proxy = excluded.use_middle_proxy,
			   apply_to_telemt = excluded.apply_to_telemt,
			   updated_at = excluded.updated_at,
			   updated_by = excluded.updated_by`,
			boolInt(cfg.Enabled), cfg.IntervalSecs, cfg.GlobalADTag,
			boolInt(cfg.UseMiddleProxy), boolInt(cfg.ApplyToTelemt), now, updatedBy)
		return err
	})
}

// SetSponsorLastRotated records the last successful rotation time.
func (s *Store) SetSponsorLastRotated(ctx context.Context, at time.Time) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE sponsor_settings SET last_rotated_at = ? WHERE id = 1`, at.UTC().Unix())
		return err
	})
}

// ListActiveSponsorAssignments returns every active client→sponsor assignment.
func (s *Store) ListActiveSponsorAssignments(ctx context.Context) ([]SponsorAssignment, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT a.client_id, COALESCE(c.username, ''), a.sponsor_id,
		        COALESCE(sp.name, ''), COALESCE(sp.ad_tag, ''),
		        a.assigned_at, a.until_at, a.active
		 FROM sponsor_assignments a
		 LEFT JOIN clients c ON c.id = a.client_id
		 LEFT JOIN sponsors sp ON sp.id = a.sponsor_id
		 WHERE a.active = 1
		 ORDER BY c.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SponsorAssignment
	for rows.Next() {
		var (
			a        SponsorAssignment
			assigned int64
			until    sql.NullInt64
			active   int
		)
		if err := rows.Scan(&a.ClientID, &a.Username, &a.SponsorID, &a.SponsorName, &a.ADTag, &assigned, &until, &active); err != nil {
			return nil, err
		}
		a.AssignedAt = time.Unix(assigned, 0).UTC()
		if until.Valid {
			t := time.Unix(until.Int64, 0).UTC()
			a.UntilAt = &t
		}
		a.Active = active != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReplaceSponsorAssignments replaces all active assignments in one transaction.
func (s *Store) ReplaceSponsorAssignments(ctx context.Context, assignments []SponsorAssignment) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sponsor_assignments`); err != nil {
			return err
		}
		for _, a := range assignments {
			var until any
			if a.UntilAt != nil {
				until = a.UntilAt.UTC().Unix()
			}
			_, err := tx.ExecContext(ctx,
				`INSERT INTO sponsor_assignments (client_id, sponsor_id, assigned_at, until_at, active)
				 VALUES (?, ?, ?, ?, ?)`,
				a.ClientID, a.SponsorID, a.AssignedAt.UTC().Unix(), until, boolInt(a.Active))
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// IncrementSponsorImpression increments the daily impression counter.
func (s *Store) IncrementSponsorImpression(ctx context.Context, day, sponsorID, clientID string, at time.Time) error {
	if day == "" || sponsorID == "" || clientID == "" {
		return errors.New("store: empty impression key")
	}
	ts := at.UTC().Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sponsor_impressions (day, sponsor_id, client_id, impressions, first_seen, last_seen)
			 VALUES (?, ?, ?, 1, ?, ?)
			 ON CONFLICT(day, sponsor_id, client_id) DO UPDATE SET
			   impressions = impressions + 1,
			   last_seen = excluded.last_seen`,
			day, sponsorID, clientID, ts, ts)
		return err
	})
}

// ListSponsorImpressions returns impressions for a day (or all when day is empty).
func (s *Store) ListSponsorImpressions(ctx context.Context, day string, limit int) ([]SponsorImpression, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	where := ""
	args := []any{}
	if day != "" {
		where = " WHERE i.day = ?"
		args = append(args, day)
	}
	args = append(args, limit)
	rows, err := s.reader.QueryContext(ctx,
		`SELECT i.day, i.sponsor_id, COALESCE(sp.name, ''), i.client_id,
		        COALESCE(c.username, ''), i.impressions, i.first_seen, i.last_seen
		 FROM sponsor_impressions i
		 LEFT JOIN sponsors sp ON sp.id = i.sponsor_id
		 LEFT JOIN clients c ON c.id = i.client_id`+where+`
		 ORDER BY i.day DESC, i.impressions DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SponsorImpression
	for rows.Next() {
		var (
			im    SponsorImpression
			first int64
			last  int64
		)
		if err := rows.Scan(&im.Day, &im.SponsorID, &im.SponsorName, &im.ClientID, &im.Username, &im.Impressions, &first, &last); err != nil {
			return nil, err
		}
		im.FirstSeen = time.Unix(first, 0).UTC()
		im.LastSeen = time.Unix(last, 0).UTC()
		out = append(out, im)
	}
	return out, rows.Err()
}

// SponsorAggregate returns impression totals and per-sponsor breakdown.
func (s *Store) SponsorAggregate(ctx context.Context, day string) (SponsorStats, error) {
	var out SponsorStats
	if err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sponsor_assignments WHERE active = 1`).Scan(&out.ActiveAssignments); err != nil {
		return out, err
	}
	if err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sponsors WHERE enabled = 1`).Scan(&out.EnabledSponsors); err != nil {
		return out, err
	}
	if err := s.reader.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(impressions), 0) FROM sponsor_impressions`).Scan(&out.AllTime); err != nil {
		return out, err
	}
	if day != "" {
		if err := s.reader.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(impressions), 0) FROM sponsor_impressions WHERE day = ?`, day).Scan(&out.Today); err != nil {
			return out, err
		}
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT sp.id, sp.name,
		        COALESCE(SUM(CASE WHEN i.day = ? THEN i.impressions ELSE 0 END), 0) AS today,
		        COALESCE(SUM(i.impressions), 0) AS all_time
		 FROM sponsors sp
		 LEFT JOIN sponsor_impressions i ON i.sponsor_id = sp.id
		 GROUP BY sp.id, sp.name
		 ORDER BY all_time DESC, sp.name`, day)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var st SponsorStat
		if err := rows.Scan(&st.SponsorID, &st.SponsorName, &st.Today, &st.AllTime); err != nil {
			return out, err
		}
		out.PerSponsor = append(out.PerSponsor, st)
	}
	return out, rows.Err()
}
