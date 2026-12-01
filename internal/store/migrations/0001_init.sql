-- 0001_init.sql — начальная схема telemt-ui (PR-1).
-- Все timestamps — unix seconds (UTC), кроме traffic_daily.day (YYYY-MM-DD).

CREATE TABLE IF NOT EXISTS schema_version (
    version    INTEGER PRIMARY KEY,
    applied_at INTEGER NOT NULL
);

-- UI-пользователи ---------------------------------------------------------
CREATE TABLE IF NOT EXISTS ui_users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'viewer' CHECK (role IN ('admin', 'viewer')),
    disabled      INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    last_login_at INTEGER
);

CREATE TABLE IF NOT EXISTS ui_sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES ui_users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    ip         TEXT,
    user_agent TEXT
);
CREATE INDEX IF NOT EXISTS idx_ui_sessions_expires ON ui_sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_ui_sessions_user ON ui_sessions(user_id);

CREATE TABLE IF NOT EXISTS ui_totp (
    user_id           TEXT PRIMARY KEY REFERENCES ui_users(id) ON DELETE CASCADE,
    secret_enc        BLOB NOT NULL,
    enabled           INTEGER NOT NULL DEFAULT 0,
    confirmed_at      INTEGER,
    recovery_codes_enc BLOB
);

CREATE TABLE IF NOT EXISTS ui_webauthn (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES ui_users(id) ON DELETE CASCADE,
    credential_id BLOB NOT NULL UNIQUE,
    public_key   BLOB NOT NULL,
    sign_count   INTEGER NOT NULL DEFAULT 0,
    name         TEXT,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);
CREATE INDEX IF NOT EXISTS idx_ui_webauthn_user ON ui_webauthn(user_id);

-- Настройки ---------------------------------------------------------------
CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    value_type TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    updated_by TEXT
);

CREATE TABLE IF NOT EXISTS settings_telemt (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    api_url    TEXT NOT NULL DEFAULT '',
    token_enc  BLOB,
    updated_at INTEGER NOT NULL,
    updated_by TEXT
);

CREATE TABLE IF NOT EXISTS settings_links (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    link_host  TEXT NOT NULL DEFAULT '',
    link_port  INTEGER NOT NULL DEFAULT 443,
    updated_at INTEGER NOT NULL,
    updated_by TEXT
);

CREATE TABLE IF NOT EXISTS settings_privacy (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    viewer_show_ip  INTEGER NOT NULL DEFAULT 0,
    updated_at      INTEGER NOT NULL,
    updated_by      TEXT
);

-- Секреты (AES-GCM) -------------------------------------------------------
CREATE TABLE IF NOT EXISTS secrets (
    id         TEXT PRIMARY KEY,
    scope      TEXT NOT NULL,
    key        TEXT NOT NULL,
    value_enc  BLOB NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (scope, key)
);

-- Клиенты telemt ----------------------------------------------------------
CREATE TABLE IF NOT EXISTS clients (
    id         TEXT PRIMARY KEY,
    username   TEXT NOT NULL UNIQUE,
    secret_enc BLOB,
    enabled    INTEGER NOT NULL DEFAULT 1,
    ad_tag     TEXT,
    expires_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS client_limits (
    client_id       TEXT PRIMARY KEY REFERENCES clients(id) ON DELETE CASCADE,
    max_tcp_conns   INTEGER,
    max_unique_ips  INTEGER,
    data_quota_bytes INTEGER,
    rate_limit_bps  INTEGER,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS client_trusted (
    client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    cidr      TEXT NOT NULL,
    PRIMARY KEY (client_id, cidr)
);

CREATE TABLE IF NOT EXISTS client_quota_state (
    client_id    TEXT PRIMARY KEY REFERENCES clients(id) ON DELETE CASCADE,
    period_start INTEGER,
    used_bytes   INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL
);

-- История IP / гео --------------------------------------------------------
CREATE TABLE IF NOT EXISTS ip_history (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    client_id    TEXT,
    ip           TEXT NOT NULL,
    country_code TEXT,
    country_name TEXT,
    asn          INTEGER,
    operator     TEXT,
    first_seen   INTEGER NOT NULL,
    last_seen    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ip_history_client_last ON ip_history(client_id, last_seen);
CREATE INDEX IF NOT EXISTS idx_ip_history_last ON ip_history(last_seen);
CREATE INDEX IF NOT EXISTS idx_ip_history_ip ON ip_history(ip);

CREATE TABLE IF NOT EXISTS ip_geo (
    ip           TEXT PRIMARY KEY,
    country_code TEXT,
    country_name TEXT,
    asn          INTEGER,
    operator     TEXT,
    updated_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ip_countries (
    country_code TEXT PRIMARY KEY,
    country_name TEXT NOT NULL,
    updated_at   INTEGER NOT NULL
);

-- Трафик ------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS traffic_daily (
    day         TEXT NOT NULL,
    client_id   TEXT NOT NULL,
    bytes_in    INTEGER NOT NULL DEFAULT 0,
    bytes_out   INTEGER NOT NULL DEFAULT 0,
    connections INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (day, client_id)
);
CREATE INDEX IF NOT EXISTS idx_traffic_daily_client ON traffic_daily(client_id);

CREATE TABLE IF NOT EXISTS traffic_totals (
    client_id  TEXT PRIMARY KEY,
    bytes_in   INTEGER NOT NULL DEFAULT 0,
    bytes_out  INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);

-- Аудит -------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS audit_events (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    ts             INTEGER NOT NULL,
    actor_id       TEXT,
    actor_username TEXT,
    actor_ip       TEXT,
    actor_country  TEXT,
    action         TEXT NOT NULL,
    target         TEXT,
    details        TEXT,
    created_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_events_ts ON audit_events(ts);
CREATE INDEX IF NOT EXISTS idx_audit_events_action ON audit_events(action);

-- Риск --------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS risk_thresholds (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    value      REAL NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS risk_events (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    ts           INTEGER NOT NULL,
    client_id    TEXT,
    severity     TEXT NOT NULL,
    reason       TEXT NOT NULL,
    ip           TEXT,
    country_code TEXT,
    details      TEXT
);
CREATE INDEX IF NOT EXISTS idx_risk_events_ts ON risk_events(ts);

-- Вебхуки -----------------------------------------------------------------
CREATE TABLE IF NOT EXISTS webhook_queue (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at      INTEGER NOT NULL,
    url             TEXT NOT NULL,
    payload         TEXT NOT NULL,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at INTEGER,
    status          TEXT NOT NULL DEFAULT 'pending',
    last_error      TEXT
);
CREATE INDEX IF NOT EXISTS idx_webhook_queue_status ON webhook_queue(status, next_attempt_at);

CREATE TABLE IF NOT EXISTS webhook_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    ts          INTEGER NOT NULL,
    url         TEXT NOT NULL,
    status      TEXT NOT NULL,
    http_status INTEGER,
    error       TEXT,
    duration_ms INTEGER
);
CREATE INDEX IF NOT EXISTS idx_webhook_log_ts ON webhook_log(ts);

-- Бэкапы ------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS backup_schedule (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    enabled       INTEGER NOT NULL DEFAULT 0,
    interval_secs INTEGER NOT NULL DEFAULT 86400,
    keep          INTEGER NOT NULL DEFAULT 7,
    updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS backup_status (
    id               INTEGER PRIMARY KEY CHECK (id = 1),
    last_started_at  INTEGER,
    last_finished_at INTEGER,
    last_status      TEXT,
    last_path        TEXT,
    last_error       TEXT,
    next_run_at      INTEGER
);

-- Квоты -------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS quota_reset_schedule (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    enabled       INTEGER NOT NULL DEFAULT 0,
    interval_secs INTEGER NOT NULL DEFAULT 2592000,
    updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS quota_reset_log (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    ts           INTEGER NOT NULL,
    client_id    TEXT,
    period_start INTEGER,
    period_end   INTEGER,
    status       TEXT,
    error        TEXT
);
CREATE INDEX IF NOT EXISTS idx_quota_reset_log_ts ON quota_reset_log(ts);

-- Конфиг telemt -----------------------------------------------------------
CREATE TABLE IF NOT EXISTS telemt_config (
    scope      TEXT NOT NULL,
    key        TEXT NOT NULL,
    value_json TEXT NOT NULL,
    type       TEXT NOT NULL,
    source     TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    updated_by TEXT,
    PRIMARY KEY (scope, key)
);

CREATE TABLE IF NOT EXISTS telemt_config_history (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    ts               INTEGER NOT NULL,
    actor            TEXT,
    changes_json     TEXT NOT NULL,
    applied          INTEGER NOT NULL DEFAULT 0,
    restart_required INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_telemt_config_history_ts ON telemt_config_history(ts);

CREATE TABLE IF NOT EXISTS config_schema (
    key              TEXT PRIMARY KEY,
    label_ru         TEXT NOT NULL,
    description_ru   TEXT NOT NULL,
    group_ru         TEXT NOT NULL,
    type             TEXT NOT NULL,
    default_json     TEXT,
    min              REAL,
    max              REAL,
    step             REAL,
    enum_values_json TEXT,
    advanced         INTEGER NOT NULL DEFAULT 0,
    requires_restart INTEGER NOT NULL DEFAULT 0,
    dangerous        INTEGER NOT NULL DEFAULT 0,
    depends_on_json  TEXT,
    deprecated       INTEGER NOT NULL DEFAULT 0,
    updated_at       INTEGER NOT NULL
);
