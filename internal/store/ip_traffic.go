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
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
	FirstSeen   time.Time
	LastSeen    time.Time
}

// UpsertIPHistory records/updates an IP for a client.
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
		_, err := tx.ExecContext(ctx,
			`INSERT INTO ip_history (client_id, ip, country_code, country_name, asn, operator, latitude, longitude, first_seen, last_seen)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(client_id, ip) DO UPDATE SET
			   country_code = excluded.country_code,
			   country_name = excluded.country_name,
			   asn = excluded.asn,
			   operator = excluded.operator,
			   latitude = excluded.latitude,
			   longitude = excluded.longitude,
			   last_seen = excluded.last_seen`,
			rec.ClientID, rec.IP, nullString(rec.CountryCode), nullString(rec.CountryName), nullASN(rec.ASN),
			nullString(rec.Operator), nullFloat64(rec.Latitude), nullFloat64(rec.Longitude),
			rec.FirstSeen.Unix(), rec.LastSeen.Unix())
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
		`SELECT id, COALESCE(client_id, ''), ip, COALESCE(country_code, ''), COALESCE(country_name, ''),
		        COALESCE(asn, 0), COALESCE(operator, ''), latitude, longitude, first_seen, last_seen
		 FROM ip_history WHERE client_id = ? ORDER BY last_seen DESC LIMIT ? OFFSET ?`,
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
		if err := rows.Scan(&r.ID, &r.ClientID, &r.IP, &r.CountryCode, &r.CountryName, &r.ASN, &r.Operator, &lat, &lon, &first, &last); err != nil {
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
		`SELECT COALESCE(country_code, ''), COALESCE(country_name, ''), COALESCE(asn, 0), COALESCE(operator, ''), latitude, longitude
		 FROM ip_geo WHERE ip = ?`, ip).
		Scan(&g.CountryCode, &g.CountryName, &g.ASN, &g.Operator, &lat, &lon)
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
			`INSERT INTO ip_geo (ip, country_code, country_name, asn, operator, latitude, longitude, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(ip) DO UPDATE SET
			   country_code = excluded.country_code,
			   country_name = excluded.country_name,
			   asn = excluded.asn,
			   operator = excluded.operator,
			   latitude = excluded.latitude,
			   longitude = excluded.longitude,
			   updated_at = excluded.updated_at`,
			ip, nullString(g.CountryCode), nullString(g.CountryName), nullASN(g.ASN), nullString(g.Operator),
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
	Operator    string
	Latitude    *float64
	Longitude   *float64
	LastSeen    time.Time
}

// ListMapPoints returns recent geolocated IPs.
func (s *Store) ListMapPoints(ctx context.Context, limit int) ([]MapPoint, error) {
	if limit <= 0 || limit > 10000 {
		limit = 5000
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT h.client_id, c.username, h.ip, COALESCE(h.country_code, ''), COALESCE(h.country_name, ''),
		        COALESCE(h.operator, ''), h.latitude, h.longitude, h.last_seen
		 FROM ip_history h JOIN clients c ON c.id = h.client_id
		 WHERE h.latitude IS NOT NULL AND h.longitude IS NOT NULL
		 ORDER BY h.last_seen DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MapPoint
	for rows.Next() {
		var (
			p    MapPoint
			lat  sql.NullFloat64
			lon  sql.NullFloat64
			seen int64
		)
		if err := rows.Scan(&p.ClientID, &p.Username, &p.IP, &p.CountryCode, &p.CountryName, &p.Operator, &lat, &lon, &seen); err != nil {
			return nil, err
		}
		p.Latitude = nullFloat64Ptr(lat)
		p.Longitude = nullFloat64Ptr(lon)
		p.LastSeen = time.Unix(seen, 0).UTC()
		out = append(out, p)
	}
	return out, rows.Err()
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
