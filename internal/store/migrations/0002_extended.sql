-- 0002_extended.sql — PR-2..PR-5: auth, geo, clients, webhooks, backups.

ALTER TABLE ui_sessions ADD COLUMN csrf_token TEXT NOT NULL DEFAULT '';
ALTER TABLE ui_sessions ADD COLUMN last_seen_at INTEGER;

ALTER TABLE ip_geo ADD COLUMN latitude REAL;
ALTER TABLE ip_geo ADD COLUMN longitude REAL;
ALTER TABLE ip_history ADD COLUMN latitude REAL;
ALTER TABLE ip_history ADD COLUMN longitude REAL;

ALTER TABLE clients ADD COLUMN note TEXT;
ALTER TABLE client_limits ADD COLUMN rate_limit_up_bps INTEGER;
ALTER TABLE client_limits ADD COLUMN rate_limit_down_bps INTEGER;

CREATE TABLE IF NOT EXISTS ui_login_attempts (
    id  INTEGER PRIMARY KEY AUTOINCREMENT,
    key TEXT NOT NULL,
    ts  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ui_login_attempts_key_ts ON ui_login_attempts(key, ts);

ALTER TABLE config_schema ADD COLUMN editable INTEGER NOT NULL DEFAULT 1;
ALTER TABLE config_schema ADD COLUMN sensitivity TEXT NOT NULL DEFAULT 'public';

CREATE TABLE IF NOT EXISTS webhook_endpoints (
    id         TEXT PRIMARY KEY,
    url        TEXT NOT NULL,
    secret_enc BLOB,
    enabled    INTEGER NOT NULL DEFAULT 1,
    events     TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

DELETE FROM ip_history
 WHERE id NOT IN (SELECT MIN(id) FROM ip_history GROUP BY client_id, ip);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ip_history_client_ip ON ip_history(client_id, ip);

INSERT OR IGNORE INTO backup_schedule (id, enabled, interval_secs, keep, updated_at)
VALUES (1, 0, 86400, 7, strftime('%s','now'));

INSERT OR IGNORE INTO backup_status (id, last_status)
VALUES (1, 'never');

INSERT OR IGNORE INTO quota_reset_schedule (id, enabled, interval_secs, updated_at)
VALUES (1, 0, 2592000, strftime('%s','now'));

INSERT OR IGNORE INTO risk_thresholds (id, name, value, updated_at) VALUES
    ('unique_ips_24h', 'Уникальных IP за 24 часа', 5, strftime('%s','now')),
    ('connections_1h', 'Соединений за час', 500, strftime('%s','now')),
    ('traffic_24h_mb', 'Трафик за 24 часа, МБ', 1024, strftime('%s','now'));
