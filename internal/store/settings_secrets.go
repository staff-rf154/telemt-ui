package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const geoipUpdateSettingKey = "geoip.update"

// GeoIPUpdateSettings is the persisted GeoIP updater configuration.
type GeoIPUpdateSettings struct {
	Source          string `json:"source"`
	FallbackSource  string `json:"fallback_source"`
	IntervalSeconds int64  `json:"interval_seconds"`
}

// GetGeoIPUpdateSettings returns saved GeoIP updater settings.
func (s *Store) GetGeoIPUpdateSettings(ctx context.Context) (GeoIPUpdateSettings, error) {
	raw, err := s.GetSetting(ctx, geoipUpdateSettingKey)
	if err != nil {
		return GeoIPUpdateSettings{}, err
	}
	var out GeoIPUpdateSettings
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return GeoIPUpdateSettings{}, fmt.Errorf("store: decode %s: %w", geoipUpdateSettingKey, err)
	}
	return out, nil
}

// SetGeoIPUpdateSettings persists GeoIP updater settings.
func (s *Store) SetGeoIPUpdateSettings(ctx context.Context, settings GeoIPUpdateSettings, updatedBy string) error {
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, geoipUpdateSettingKey, string(data), "json", updatedBy)
}

// TelemtSettings is the persisted Control API connection.
type TelemtSettings struct {
	APIURL    string
	TokenEnc  []byte
	UpdatedAt time.Time
	UpdatedBy string
}

// GetTelemtSettings returns the connection settings (token encrypted).
func (s *Store) GetTelemtSettings(ctx context.Context) (TelemtSettings, error) {
	var (
		out     TelemtSettings
		updated int64
		by      sql.NullString
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT api_url, token_enc, updated_at, updated_by FROM settings_telemt WHERE id = 1`).
		Scan(&out.APIURL, &out.TokenEnc, &updated, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return TelemtSettings{}, ErrNotFound
	}
	if err != nil {
		return TelemtSettings{}, err
	}
	out.UpdatedAt = time.Unix(updated, 0).UTC()
	out.UpdatedBy = by.String
	return out, nil
}

// SetTelemtSettings upserts the connection settings.
func (s *Store) SetTelemtSettings(ctx context.Context, apiURL string, tokenEnc []byte, updatedBy string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO settings_telemt (id, api_url, token_enc, updated_at, updated_by)
			 VALUES (1, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   api_url = excluded.api_url,
			   token_enc = excluded.token_enc,
			   updated_at = excluded.updated_at,
			   updated_by = excluded.updated_by`,
			apiURL, tokenEnc, now, updatedBy)
		return err
	})
}

// LinkSettings is the persisted public link address.
type LinkSettings struct {
	Host      string
	Port      int
	UpdatedAt time.Time
	UpdatedBy string
}

// GetLinkSettings returns link settings.
func (s *Store) GetLinkSettings(ctx context.Context) (LinkSettings, error) {
	var (
		out     LinkSettings
		updated int64
		by      sql.NullString
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT link_host, link_port, updated_at, updated_by FROM settings_links WHERE id = 1`).
		Scan(&out.Host, &out.Port, &updated, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return LinkSettings{}, ErrNotFound
	}
	if err != nil {
		return LinkSettings{}, err
	}
	out.UpdatedAt = time.Unix(updated, 0).UTC()
	out.UpdatedBy = by.String
	return out, nil
}

// SetLinkSettings upserts link settings.
func (s *Store) SetLinkSettings(ctx context.Context, host string, port int, updatedBy string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO settings_links (id, link_host, link_port, updated_at, updated_by)
			 VALUES (1, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   link_host = excluded.link_host,
			   link_port = excluded.link_port,
			   updated_at = excluded.updated_at,
			   updated_by = excluded.updated_by`,
			host, port, now, updatedBy)
		return err
	})
}

// PrivacySettings holds privacy switches.
type PrivacySettings struct {
	ViewerShowIP bool
	UpdatedAt    time.Time
	UpdatedBy    string
}

// GetPrivacySettings returns privacy settings.
func (s *Store) GetPrivacySettings(ctx context.Context) (PrivacySettings, error) {
	var (
		out     PrivacySettings
		show    int
		updated int64
		by      sql.NullString
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT viewer_show_ip, updated_at, updated_by FROM settings_privacy WHERE id = 1`).
		Scan(&show, &updated, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return PrivacySettings{}, ErrNotFound
	}
	if err != nil {
		return PrivacySettings{}, err
	}
	out.ViewerShowIP = show != 0
	out.UpdatedAt = time.Unix(updated, 0).UTC()
	out.UpdatedBy = by.String
	return out, nil
}

// SetPrivacySettings upserts privacy settings.
func (s *Store) SetPrivacySettings(ctx context.Context, viewerShowIP bool, updatedBy string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO settings_privacy (id, viewer_show_ip, updated_at, updated_by)
			 VALUES (1, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   viewer_show_ip = excluded.viewer_show_ip,
			   updated_at = excluded.updated_at,
			   updated_by = excluded.updated_by`,
			boolInt(viewerShowIP), now, updatedBy)
		return err
	})
}

// TOTPSecret is the encrypted TOTP state of a user.
type TOTPSecret struct {
	UserID           string
	SecretEnc        []byte
	Enabled          bool
	ConfirmedAt      *time.Time
	RecoveryCodesEnc []byte
}

// GetTOTP returns the TOTP state for a user.
func (s *Store) GetTOTP(ctx context.Context, userID string) (TOTPSecret, error) {
	var (
		out       TOTPSecret
		enabled   int
		confirmed sql.NullInt64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT user_id, secret_enc, enabled, confirmed_at, recovery_codes_enc FROM ui_totp WHERE user_id = ?`, userID).
		Scan(&out.UserID, &out.SecretEnc, &enabled, &confirmed, &out.RecoveryCodesEnc)
	if errors.Is(err, sql.ErrNoRows) {
		return TOTPSecret{}, ErrNotFound
	}
	if err != nil {
		return TOTPSecret{}, err
	}
	out.Enabled = enabled != 0
	if confirmed.Valid {
		t := time.Unix(confirmed.Int64, 0).UTC()
		out.ConfirmedAt = &t
	}
	return out, nil
}

// SetTOTP upserts TOTP state.
func (s *Store) SetTOTP(ctx context.Context, userID string, secretEnc []byte, enabled bool, confirmedAt *time.Time, recoveryEnc []byte) error {
	var confirmed any
	if confirmedAt != nil {
		confirmed = confirmedAt.UTC().Unix()
	}
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO ui_totp (user_id, secret_enc, enabled, confirmed_at, recovery_codes_enc)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(user_id) DO UPDATE SET
			   secret_enc = excluded.secret_enc,
			   enabled = excluded.enabled,
			   confirmed_at = excluded.confirmed_at,
			   recovery_codes_enc = excluded.recovery_codes_enc`,
			userID, secretEnc, boolInt(enabled), confirmed, recoveryEnc)
		return err
	})
}

// DeleteTOTP removes TOTP state.
func (s *Store) DeleteTOTP(ctx context.Context, userID string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM ui_totp WHERE user_id = ?`, userID)
		return err
	})
}
