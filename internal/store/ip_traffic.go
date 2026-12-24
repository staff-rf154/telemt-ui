package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// GeoInfo is geolocation data for an IP.
type GeoInfo struct {
	CountryCode string
	CountryName string
	City        string
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
}

// IPRecord is one row of IP history.
type IPRecord struct {
	ID          int64
	ClientID    string
	IP          string
	CountryCode string
	CountryName string
	City        string
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
	FirstSeen   time.Time
	LastSeen    time.Time
}

// UpsertIPHistory records/updates the latest IP row for a client.
func (s *Store) UpsertIPHistory(ctx context.Context, rec IPRecord) error {
	if rec.IP == "" {
		return errors.New("store: empty ip")
	}
	now := time.Now().UTC()
	if rec.FirstSeen.IsZero() {
		rec.FirstSeen = now
	}
	if rec.LastSeen.IsZero() {
		rec.LastSeen = now
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM ip_history WHERE client_id = ? AND ip = ? ORDER BY last_seen DESC, id DESC LIMIT 1`,
			rec.ClientID, rec.IP).Scan(&id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx,
				`INSERT INTO ip_history (client_id, ip, country_code, country_name, city, asn, operator, latitude, longitude, first_seen, last_seen)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				rec.ClientID, rec.IP, nullString(rec.CountryCode), nullString(rec.CountryName), nullString(rec.City), nullASN(rec.ASN),
				nullString(rec.Operator), nullFloat64(rec.Latitude), nullFloat64(rec.Longitude),
				rec.FirstSeen.Unix(), rec.LastSeen.Unix())
			return err
		case err != nil:
			return err
		default:
			_, err = tx.ExecContext(ctx,
				`UPDATE ip_history SET
				   country_code = ?, country_name = ?, city = ?, asn = ?, operator = ?,
				   latitude = ?, longitude = ?, last_seen = ?
				 WHERE id = ?`,
				nullString(rec.CountryCode), nullString(rec.CountryName), nullString(rec.City), nullASN(rec.ASN),
				nullString(rec.Operator), nullFloat64(rec.Latitude), nullFloat64(rec.Longitude),
				rec.LastSeen.Unix(), id)
			return err
		}
	})
}

// InsertIPHistory inserts a new connection row for a client and returns its id.
func (s *Store) InsertIPHistory(ctx context.Context, rec IPRecord) (int64, error) {
	if rec.IP == "" {
		return 0, errors.New("store: empty ip")
	}
	now := time.Now().UTC()
	if rec.FirstSeen.IsZero() {
		rec.FirstSeen = now
	}
	if rec.LastSeen.IsZero() {
		rec.LastSeen = now
	}
	var id int64
	err := s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO ip_history (client_id, ip, country_code, country_name, city, asn, operator, latitude, longitude, first_seen, last_seen)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ClientID, rec.IP, nullString(rec.CountryCode), nullString(rec.CountryName), nullString(rec.City), nullASN(rec.ASN),
			nullString(rec.Operator), nullFloat64(rec.Latitude), nullFloat64(rec.Longitude),
			rec.FirstSeen.Unix(), rec.LastSeen.Unix())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	return id, err
}

// TouchIPHistory updates last_seen of an active connection row.
func (s *Store) TouchIPHistory(ctx context.Context, id int64, lastSeen time.Time) error {
	if lastSeen.IsZero() {
		lastSeen = time.Now().UTC()
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ip_history SET last_seen = ? WHERE id = ?`, lastSeen.Unix(), id)
		return err
	})
}

// ListIPHistory returns IP history for a client.
func (s *Store) ListIPHistory(ctx context.Context, clientID string, limit, offset int) ([]IPRecord, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, COALESCE(client_id, ''), ip, COALESCE(country_code, ''), COALESCE(country_name, ''), COALESCE(city, ''),
		        COALESCE(asn, 0), COALESCE(operator, ''), latitude, longitude, first_seen, last_seen
		 FROM ip_history WHERE client_id = ? ORDER BY last_seen DESC, id DESC LIMIT ? OFFSET ?`,
		clientID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IPRecord
	for rows.Next() {
		var (
			r        IPRecord
			lat, lon sql.NullFloat64
			first    int64
			last     int64
		)
		if err := rows.Scan(&r.ID, &r.ClientID, &r.IP, &r.CountryCode, &r.CountryName, &r.City, &r.ASN, &r.Operator, &lat, &lon, &first, &last); err != nil {
			return nil, err
		}
		r.Latitude = nullFloat64Ptr(lat)
		r.Longitude = nullFloat64Ptr(lon)
		r.FirstSeen = time.Unix(first, 0).UTC()
		r.LastSeen = time.Unix(last, 0).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetIPGeo reads cached geolocation.
func (s *Store) GetIPGeo(ctx context.Context, ip string) (GeoInfo, error) {
	var (
		g        GeoInfo
		lat, lon sql.NullFloat64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT COALESCE(country_code, ''), COALESCE(country_name, ''), COALESCE(city, ''), COALESCE(asn, 0), COALESCE(operator, ''), latitude, longitude
		 FROM ip_geo WHERE ip = ?`, ip).
		Scan(&g.CountryCode, &g.CountryName, &g.City, &g.ASN, &g.Operator, &lat, &lon)
	if errors.Is(err, sql.ErrNoRows) {
		return GeoInfo{}, ErrNotFound
	}
	if err != nil {
		return GeoInfo{}, err
	}
	g.Latitude = nullFloat64Ptr(lat)
	g.Longitude = nullFloat64Ptr(lon)
	return g, nil
}

// UpsertIPGeo caches geolocation.
func (s *Store) UpsertIPGeo(ctx context.Context, ip string, g GeoInfo) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO ip_geo (ip, country_code, country_name, city, asn, operator, latitude, longitude, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(ip) DO UPDATE SET
			   country_code = excluded.country_code,
			   country_name = excluded.country_name,
			   city = excluded.city,
			   asn = excluded.asn,
			   operator = excluded.operator,
			   latitude = excluded.latitude,
			   longitude = excluded.longitude,
			   updated_at = excluded.updated_at`,
			ip, nullString(g.CountryCode), nullString(g.CountryName), nullString(g.City), nullASN(g.ASN), nullString(g.Operator),
			nullFloat64(g.Latitude), nullFloat64(g.Longitude), now)
		return err
	})
}

// AddTrafficDaily adds counters to the daily table.
func (s *Store) AddTrafficDaily(ctx context.Context, day, clientID string, bytesIn, bytesOut, connections int64) error {
	if day == "" || clientID == "" {
		return errors.New("store: empty traffic key")
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO traffic_daily (day, client_id, bytes_in, bytes_out, connections)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(day, client_id) DO UPDATE SET
			   bytes_in = bytes_in + excluded.bytes_in,
			   bytes_out = bytes_out + excluded.bytes_out,
			   connections = connections + excluded.connections`,
			day, clientID, bytesIn, bytesOut, connections)
		return err
	})
}

// AddTrafficTotals adds counters to totals.
func (s *Store) AddTrafficTotals(ctx context.Context, clientID string, bytesIn, bytesOut int64) error {
	if clientID == "" {
		return errors.New("store: empty client id")
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO traffic_totals (client_id, bytes_in, bytes_out, updated_at)
			 VALUES (?, ?, ?, ?)
			 ON CONFLICT(client_id) DO UPDATE SET
			   bytes_in = bytes_in + excluded.bytes_in,
			   bytes_out = bytes_out + excluded.bytes_out,
			   updated_at = excluded.updated_at`,
			clientID, bytesIn, bytesOut, now)
		return err
	})
}

// GetClientTrafficCounter returns the last total_octets seen for a client.
func (s *Store) GetClientTrafficCounter(ctx context.Context, clientID string) (int64, error) {
	var total int64
	err := s.reader.QueryRowContext(ctx,
		`SELECT total_octets FROM client_traffic_state WHERE client_id = ?`, clientID).
		Scan(&total)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return total, err
}

// SetClientTrafficCounter stores the last total_octets seen for a client.
func (s *Store) SetClientTrafficCounter(ctx context.Context, clientID string, total int64) error {
	if clientID == "" {
		return errors.New("store: empty client id")
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO client_traffic_state (client_id, total_octets, updated_at)
			 VALUES (?, ?, ?)
			 ON CONFLICT(client_id) DO UPDATE SET
			   total_octets = excluded.total_octets,
			   updated_at = excluded.updated_at`,
			clientID, total, now)
		return err
	})
}

// TrafficTotals is a totals row.
type TrafficTotals struct {
	ClientID  string
	BytesIn   int64
	BytesOut  int64
	UpdatedAt time.Time
}

// GetTrafficTotals returns totals for a client.
func (s *Store) GetTrafficTotals(ctx context.Context, clientID string) (TrafficTotals, error) {
	var (
		t   TrafficTotals
		upd int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT client_id, bytes_in, bytes_out, updated_at FROM traffic_totals WHERE client_id = ?`, clientID).
		Scan(&t.ClientID, &t.BytesIn, &t.BytesOut, &upd)
	if errors.Is(err, sql.ErrNoRows) {
		return TrafficTotals{ClientID: clientID}, nil
	}
	if err != nil {
		return TrafficTotals{}, err
	}
	t.UpdatedAt = time.Unix(upd, 0).UTC()
	return t, nil
}

// ListTrafficTotals returns all totals.
func (s *Store) ListTrafficTotals(ctx context.Context) ([]TrafficTotals, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT client_id, bytes_in, bytes_out, updated_at FROM traffic_totals ORDER BY bytes_in + bytes_out DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrafficTotals
	for rows.Next() {
		var (
			t   TrafficTotals
			upd int64
		)
		if err := rows.Scan(&t.ClientID, &t.BytesIn, &t.BytesOut, &upd); err != nil {
			return nil, err
		}
		t.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

// TrafficDaily is a daily traffic row.
type TrafficDaily struct {
	Day         string
	ClientID    string
	BytesIn     int64
	BytesOut    int64
	Connections int64
}

// ListTrafficDailyForClient returns daily traffic for one client.
func (s *Store) ListTrafficDailyForClient(ctx context.Context, clientID string, days int) ([]TrafficDaily, error) {
	if days <= 0 {
		days = 30
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")
	rows, err := s.reader.QueryContext(ctx,
		`SELECT day, client_id, bytes_in, bytes_out, connections FROM traffic_daily
		 WHERE client_id = ? AND day >= ? ORDER BY day`, clientID, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrafficDaily
	for rows.Next() {
		var t TrafficDaily
		if err := rows.Scan(&t.Day, &t.ClientID, &t.BytesIn, &t.BytesOut, &t.Connections); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListTrafficDaily returns the last days of traffic.
func (s *Store) ListTrafficDaily(ctx context.Context, days int) ([]TrafficDaily, error) {
	if days <= 0 {
		days = 30
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")
	rows, err := s.reader.QueryContext(ctx,
		`SELECT day, client_id, bytes_in, bytes_out, connections FROM traffic_daily
		 WHERE day >= ? ORDER BY day`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrafficDaily
	for rows.Next() {
		var d TrafficDaily
		if err := rows.Scan(&d.Day, &d.ClientID, &d.BytesIn, &d.BytesOut, &d.Connections); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SumTrafficToday(ctx context.Context) (int64, error) {
	var total int64
	err := s.reader.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(bytes_in + bytes_out), 0) FROM traffic_daily
		 WHERE day = strftime('%Y-%m-%d', 'now', 'localtime')`).Scan(&total)
	return total, err
}

// DeleteExpiredData applies retention.
func (s *Store) DeleteExpiredData(ctx context.Context, retention time.Duration) error {
	if retention <= 0 {
		return errors.New("store: non-positive retention")
	}
	cutoff := time.Now().UTC().Add(-retention).Unix()
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM ip_history WHERE last_seen < ?`,
			`DELETE FROM audit_events WHERE ts < ?`,
			`DELETE FROM webhook_log WHERE ts < ?`,
			`DELETE FROM telemt_config_history WHERE ts < ?`,
			`DELETE FROM ui_login_attempts WHERE ts < ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, cutoff); err != nil {
				return err
			}
		}
		return nil
	})
}

func nullASN(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullFloat64(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullFloat64Ptr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	x := v.Float64
	return &x
}

// MapPoint is an IP with geolocation for the map view.
type MapPoint struct {
	ClientID    string
	Username    string
	IP          string
	CountryCode string
	CountryName string
	City        string
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
	FirstSeen   time.Time
	LastSeen    time.Time
}

// MapClient is a client with geolocated IPs in the selected period.
type MapClient struct {
	ID       string
	Username string
	Points   int
}

// ListMapPoints returns the latest geolocated IP for each client.
func (s *Store) ListMapPoints(ctx context.Context, limit int) ([]MapPoint, error) {
	points, _, err := s.ListMapPointsFiltered(ctx, "", time.Time{}, limit)
	return points, err
}

func scanMapPoints(rows *sql.Rows) ([]MapPoint, error) {
	defer rows.Close()
	var out []MapPoint
	for rows.Next() {
		var (
			p           MapPoint
			lat, lon    sql.NullFloat64
			first, last int64
		)
		if err := rows.Scan(&p.ClientID, &p.Username, &p.IP, &p.CountryCode, &p.CountryName, &p.City,
			&p.ASN, &p.Operator, &lat, &lon, &first, &last); err != nil {
			return nil, err
		}
		p.Latitude = nullFloat64Ptr(lat)
		p.Longitude = nullFloat64Ptr(lon)
		p.FirstSeen = time.Unix(first, 0).UTC()
		p.LastSeen = time.Unix(last, 0).UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListMapPointsFiltered returns geolocated IPs filtered by client and period.
// Without a client it returns only the latest point per client; with a client
// it returns the full connection history ordered by first_seen.
func (s *Store) ListMapPointsFiltered(ctx context.Context, clientID string, since time.Time, limit int) ([]MapPoint, int, error) {
	if limit <= 0 || limit > 10000 {
		limit = 5000
	}
	where := ` WHERE h.latitude IS NOT NULL AND h.longitude IS NOT NULL`
	args := make([]any, 0, 3)
	if !since.IsZero() {
		where += ` AND h.last_seen >= ?`
		args = append(args, since.UTC().Unix())
	}
	if clientID == "" {
		var total int
		if err := s.reader.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT h.client_id) FROM ip_history h JOIN clients c ON c.id = h.client_id`+where,
			args...).Scan(&total); err != nil {
			return nil, 0, err
		}
		inner := `SELECT h.client_id, c.username, h.ip, COALESCE(h.country_code, '') AS country_code,
		        COALESCE(h.country_name, '') AS country_name, COALESCE(h.city, '') AS city,
		        COALESCE(h.asn, 0) AS asn, COALESCE(h.operator, '') AS operator,
		        h.latitude, h.longitude, h.first_seen, h.last_seen,
		        ROW_NUMBER() OVER (PARTITION BY h.client_id ORDER BY h.last_seen DESC, h.first_seen DESC, h.ip DESC) AS rn
		 FROM ip_history h JOIN clients c ON c.id = h.client_id` + where
		query := `SELECT client_id, username, ip, country_code, country_name, city, asn, operator,
		        latitude, longitude, first_seen, last_seen
		 FROM (` + inner + `) sub WHERE sub.rn = 1
		 ORDER BY sub.last_seen DESC, sub.username ASC, sub.ip ASC LIMIT ?`
		rows, err := s.reader.QueryContext(ctx, query, append(append([]any{}, args...), limit)...)
		if err != nil {
			return nil, 0, err
		}
		out, err := scanMapPoints(rows)
		if err != nil {
			return nil, 0, err
		}
		return out, total, nil
	}
	where += ` AND h.client_id = ?`
	args = append(args, clientID)
	from := ` FROM ip_history h JOIN clients c ON c.id = h.client_id` + where

	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT h.client_id, c.username, h.ip, COALESCE(h.country_code, ''), COALESCE(h.country_name, ''), COALESCE(h.city, ''),
		        COALESCE(h.asn, 0), COALESCE(h.operator, ''), h.latitude, h.longitude, h.first_seen, h.last_seen`+
			from+` ORDER BY h.first_seen ASC, h.last_seen ASC, h.ip ASC LIMIT ?`,
		append(append([]any{}, args...), limit)...)
	if err != nil {
		return nil, 0, err
	}
	out, err := scanMapPoints(rows)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ListMapClients returns clients that have geolocated IPs; Points is counted
// for the selected period (all time when since is zero).
func (s *Store) ListMapClients(ctx context.Context, since time.Time) ([]MapClient, error) {
	var args []any
	countExpr := `COUNT(*)`
	if !since.IsZero() {
		countExpr = `SUM(CASE WHEN h.last_seen >= ? THEN 1 ELSE 0 END)`
		args = append(args, since.UTC().Unix())
	}
	query := `SELECT h.client_id, c.username, ` + countExpr + `
		FROM ip_history h JOIN clients c ON c.id = h.client_id
		WHERE h.latitude IS NOT NULL AND h.longitude IS NOT NULL
		GROUP BY h.client_id, c.username ORDER BY c.username ASC`
	rows, err := s.reader.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MapClient
	for rows.Next() {
		var item MapClient
		if err := rows.Scan(&item.ID, &item.Username, &item.Points); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RefreshIPGeo re-resolves geolocation for all IPs already stored in history.
func (s *Store) RefreshIPGeo(ctx context.Context, lookup func(string) GeoInfo) (int, error) {
	if lookup == nil {
		return 0, nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT DISTINCT ip FROM ip_history WHERE ip <> '' ORDER BY ip`)
	if err != nil {
		return 0, err
	}
	type update struct {
		ip string
		g  GeoInfo
	}
	var updates []update
	for rows.Next() {
		var ip string
		if err := rows.Scan(&ip); err != nil {
			rows.Close()
			return 0, err
		}
		g := lookup(ip)
		if g.CountryCode == "" && g.CountryName == "" && g.City == "" && g.ASN == 0 && g.Operator == "" && g.Latitude == nil && g.Longitude == nil {
			continue
		}
		updates = append(updates, update{ip: ip, g: g})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(updates) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Unix()
	err = s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		histStmt, err := tx.PrepareContext(ctx,
			`UPDATE ip_history SET
			   country_code = COALESCE(NULLIF(?, ''), country_code),
			   country_name = COALESCE(NULLIF(?, ''), country_name),
			   city = COALESCE(NULLIF(?, ''), city),
			   asn = CASE WHEN ? > 0 THEN ? ELSE asn END,
			   operator = COALESCE(NULLIF(?, ''), operator),
			   latitude = COALESCE(?, latitude),
			   longitude = COALESCE(?, longitude)
			 WHERE ip = ?`)
		if err != nil {
			return err
		}
		defer histStmt.Close()
		geoStmt, err := tx.PrepareContext(ctx,
			`INSERT INTO ip_geo (ip, country_code, country_name, city, asn, operator, latitude, longitude, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(ip) DO UPDATE SET
			   country_code = COALESCE(NULLIF(excluded.country_code, ''), ip_geo.country_code),
			   country_name = COALESCE(NULLIF(excluded.country_name, ''), ip_geo.country_name),
			   city = COALESCE(NULLIF(excluded.city, ''), ip_geo.city),
			   asn = CASE WHEN excluded.asn > 0 THEN excluded.asn ELSE ip_geo.asn END,
			   operator = COALESCE(NULLIF(excluded.operator, ''), ip_geo.operator),
			   latitude = COALESCE(excluded.latitude, ip_geo.latitude),
			   longitude = COALESCE(excluded.longitude, ip_geo.longitude),
			   updated_at = excluded.updated_at`)
		if err != nil {
			return err
		}
		defer geoStmt.Close()
		for _, item := range updates {
			g := item.g
			if _, err := histStmt.ExecContext(ctx,
				g.CountryCode, g.CountryName, g.City, g.ASN, g.ASN, g.Operator,
				nullFloat64(g.Latitude), nullFloat64(g.Longitude), item.ip); err != nil {
				return err
			}
			if _, err := geoStmt.ExecContext(ctx,
				item.ip, nullString(g.CountryCode), nullString(g.CountryName), nullString(g.City), nullASN(g.ASN),
				nullString(g.Operator), nullFloat64(g.Latitude), nullFloat64(g.Longitude), now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(updates), nil
}

// CountNewCountries counts distinct non-local countries first seen since a time.
func (s *Store) CountNewCountries(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT country_code) FROM ip_history
		 WHERE first_seen >= ? AND country_code IS NOT NULL AND country_code NOT IN ('', 'local')`,
		since.UTC().Unix()).Scan(&n)
	return n, err
}
