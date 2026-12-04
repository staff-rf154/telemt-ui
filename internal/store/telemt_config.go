package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ConfigValue is one flat telemt config value.
type ConfigValue struct {
	Scope     string
	Key       string
	ValueJSON string
	Type      string
	Source    string
	UpdatedAt time.Time
	UpdatedBy string
}

// UpsertConfigValues writes a batch of flat config values.
func (s *Store) UpsertConfigValues(ctx context.Context, scope string, values []ConfigValue) error {
	return s.writeConfigValues(ctx, scope, values, false)
}

// ReplaceConfigValues writes a batch replacing all values for the scope.
func (s *Store) ReplaceConfigValues(ctx context.Context, scope string, values []ConfigValue) error {
	return s.writeConfigValues(ctx, scope, values, true)
}

func (s *Store) writeConfigValues(ctx context.Context, scope string, values []ConfigValue, replace bool) error {
	if scope == "" {
		return errors.New("store: empty config scope")
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if replace {
			if _, err := tx.ExecContext(ctx, `DELETE FROM telemt_config WHERE scope = ?`, scope); err != nil {
				return err
			}
		}
		for _, v := range values {
			if v.Key == "" || v.ValueJSON == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO telemt_config (scope, key, value_json, type, source, updated_at, updated_by)
				 VALUES (?, ?, ?, ?, ?, ?, ?)
				 ON CONFLICT(scope, key) DO UPDATE SET
				   value_json = excluded.value_json,
				   type = excluded.type,
				   source = excluded.source,
				   updated_at = excluded.updated_at,
				   updated_by = excluded.updated_by`,
				scope, v.Key, v.ValueJSON, v.Type, v.Source, now, v.UpdatedBy); err != nil {
				return err
			}
		}
		return nil
	})
}

// ListConfigValues returns all values for a scope.
func (s *Store) ListConfigValues(ctx context.Context, scope string) ([]ConfigValue, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT scope, key, value_json, type, source, updated_at, COALESCE(updated_by, '')
		 FROM telemt_config WHERE scope = ? ORDER BY key`, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfigValue
	for rows.Next() {
		var (
			v   ConfigValue
			upd int64
		)
		if err := rows.Scan(&v.Scope, &v.Key, &v.ValueJSON, &v.Type, &v.Source, &upd, &v.UpdatedBy); err != nil {
			return nil, err
		}
		v.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetConfigValue returns one value.
func (s *Store) GetConfigValue(ctx context.Context, scope, key string) (ConfigValue, error) {
	var (
		v   ConfigValue
		upd int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT scope, key, value_json, type, source, updated_at, COALESCE(updated_by, '')
		 FROM telemt_config WHERE scope = ? AND key = ?`, scope, key).
		Scan(&v.Scope, &v.Key, &v.ValueJSON, &v.Type, &v.Source, &upd, &v.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return ConfigValue{}, ErrNotFound
	}
	if err != nil {
		return ConfigValue{}, err
	}
	v.UpdatedAt = time.Unix(upd, 0).UTC()
	return v, nil
}

// DeleteConfigValue removes one value.
func (s *Store) DeleteConfigValue(ctx context.Context, scope, key string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM telemt_config WHERE scope = ? AND key = ?`, scope, key)
		return err
	})
}

// ConfigHistoryEntry is one change set.
type ConfigHistoryEntry struct {
	ID              int64
	TS              time.Time
	Actor           string
	ChangesJSON     string
	Applied         bool
	RestartRequired bool
}

// AppendConfigHistory records a config change set.
func (s *Store) AppendConfigHistory(ctx context.Context, actor, changesJSON string, applied, restartRequired bool) (int64, error) {
	var id int64
	now := time.Now().UTC().Unix()
	err := s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO telemt_config_history (ts, actor, changes_json, applied, restart_required)
			 VALUES (?, ?, ?, ?, ?)`,
			now, actor, changesJSON, boolInt(applied), boolInt(restartRequired))
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	return id, err
}

// MarkConfigHistoryApplied updates the applied flag.
func (s *Store) MarkConfigHistoryApplied(ctx context.Context, id int64, applied bool) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE telemt_config_history SET applied = ? WHERE id = ?`, boolInt(applied), id)
		return err
	})
}

// ListConfigHistory returns recent history entries.
func (s *Store) ListConfigHistory(ctx context.Context, limit, offset int) ([]ConfigHistoryEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, ts, COALESCE(actor, ''), changes_json, applied, restart_required
		 FROM telemt_config_history ORDER BY id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfigHistoryEntry
	for rows.Next() {
		var (
			e       ConfigHistoryEntry
			ts      int64
			applied int
			restart int
		)
		if err := rows.Scan(&e.ID, &ts, &e.Actor, &e.ChangesJSON, &applied, &restart); err != nil {
			return nil, err
		}
		e.TS = time.Unix(ts, 0).UTC()
		e.Applied = applied != 0
		e.RestartRequired = restart != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetConfigHistory returns one history entry.
func (s *Store) GetConfigHistory(ctx context.Context, id int64) (ConfigHistoryEntry, error) {
	var (
		e       ConfigHistoryEntry
		ts      int64
		applied int
		restart int
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT id, ts, COALESCE(actor, ''), changes_json, applied, restart_required
		 FROM telemt_config_history WHERE id = ?`, id).
		Scan(&e.ID, &ts, &e.Actor, &e.ChangesJSON, &applied, &restart)
	if errors.Is(err, sql.ErrNoRows) {
		return ConfigHistoryEntry{}, ErrNotFound
	}
	if err != nil {
		return ConfigHistoryEntry{}, err
	}
	e.TS = time.Unix(ts, 0).UTC()
	e.Applied = applied != 0
	e.RestartRequired = restart != 0
	return e, nil
}

// SchemaParam is a config_schema row.
type SchemaParam struct {
	Key             string
	LabelRU         string
	DescriptionRU   string
	GroupRU         string
	Type            string
	DefaultJSON     string
	Min             *float64
	Max             *float64
	Step            *float64
	EnumJSON        string
	Advanced        bool
	RequiresRestart bool
	Dangerous       bool
	DependsOnJSON   string
	Deprecated      bool
	Editable        bool
	Sensitivity     string
}

// ReplaceSchema upserts the complete schema and marks missing keys deprecated.
func (s *Store) ReplaceSchema(ctx context.Context, params []SchemaParam) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE config_schema SET deprecated = 1`); err != nil {
			return err
		}
		for _, p := range params {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO config_schema (key, label_ru, description_ru, group_ru, type, default_json, min, max, step,
				   enum_values_json, advanced, requires_restart, dangerous, depends_on_json, deprecated, editable, sensitivity, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)
				 ON CONFLICT(key) DO UPDATE SET
				   label_ru = excluded.label_ru,
				   description_ru = excluded.description_ru,
				   group_ru = excluded.group_ru,
				   type = excluded.type,
				   default_json = excluded.default_json,
				   min = excluded.min,
				   max = excluded.max,
				   step = excluded.step,
				   enum_values_json = excluded.enum_values_json,
				   advanced = excluded.advanced,
				   requires_restart = excluded.requires_restart,
				   dangerous = excluded.dangerous,
				   depends_on_json = excluded.depends_on_json,
				   deprecated = 0,
				   editable = excluded.editable,
				   sensitivity = excluded.sensitivity,
				   updated_at = excluded.updated_at`,
				p.Key, p.LabelRU, p.DescriptionRU, p.GroupRU, p.Type, nullString(p.DefaultJSON), nullFloat64(p.Min), nullFloat64(p.Max), nullFloat64(p.Step),
				nullString(p.EnumJSON), boolInt(p.Advanced), boolInt(p.RequiresRestart), boolInt(p.Dangerous), nullString(p.DependsOnJSON),
				boolInt(p.Editable), p.Sensitivity, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// ListSchema returns all schema rows.
func (s *Store) ListSchema(ctx context.Context) ([]SchemaParam, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT key, label_ru, description_ru, group_ru, type, COALESCE(default_json, ''), min, max, step,
		        COALESCE(enum_values_json, ''), advanced, requires_restart, dangerous, COALESCE(depends_on_json, ''), deprecated,
		        COALESCE(editable, 1), COALESCE(sensitivity, 'public')
		 FROM config_schema ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SchemaParam
	for rows.Next() {
		var (
			p          SchemaParam
			min, max   sql.NullFloat64
			step       sql.NullFloat64
			advanced   int
			restart    int
			dangerous  int
			deprecated int
			editable   int
		)
		if err := rows.Scan(&p.Key, &p.LabelRU, &p.DescriptionRU, &p.GroupRU, &p.Type, &p.DefaultJSON, &min, &max, &step,
			&p.EnumJSON, &advanced, &restart, &dangerous, &p.DependsOnJSON, &deprecated, &editable, &p.Sensitivity); err != nil {
			return nil, err
		}
		p.Min = nullFloat64Ptr(min)
		p.Max = nullFloat64Ptr(max)
		p.Step = nullFloat64Ptr(step)
		p.Advanced = advanced != 0
		p.RequiresRestart = restart != 0
		p.Dangerous = dangerous != 0
		p.Deprecated = deprecated != 0
		p.Editable = editable != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// CountSchema returns the number of schema rows.
func (s *Store) CountSchema(ctx context.Context) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM config_schema`).Scan(&n)
	return n, err
}
