-- 0006_sponsors.sql — спонсорские ad-теги, настройки, назначения и показы.
-- Все timestamps — unix seconds (UTC), day — YYYY-MM-DD (локальная дата).

CREATE TABLE IF NOT EXISTS sponsors (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    ad_tag     TEXT NOT NULL UNIQUE,
    channel    TEXT NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sponsor_settings (
    id               INTEGER PRIMARY KEY CHECK (id = 1),
    enabled          INTEGER NOT NULL DEFAULT 0,
    interval_secs    INTEGER NOT NULL DEFAULT 86400,
    global_ad_tag    TEXT NOT NULL DEFAULT '',
    use_middle_proxy INTEGER NOT NULL DEFAULT 0,
    apply_to_telemt  INTEGER NOT NULL DEFAULT 1,
    last_rotated_at  INTEGER,
    updated_at       INTEGER NOT NULL,
    updated_by       TEXT
);

INSERT OR IGNORE INTO sponsor_settings
    (id, enabled, interval_secs, global_ad_tag, use_middle_proxy, apply_to_telemt, updated_at)
VALUES
    (1, 0, 86400, '', 0, 1, strftime('%s','now'));

CREATE TABLE IF NOT EXISTS sponsor_assignments (
    client_id   TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    sponsor_id  TEXT NOT NULL REFERENCES sponsors(id) ON DELETE CASCADE,
    assigned_at INTEGER NOT NULL,
    until_at    INTEGER,
    active      INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (client_id, sponsor_id)
);
CREATE INDEX IF NOT EXISTS idx_sponsor_assignments_sponsor ON sponsor_assignments(sponsor_id);
CREATE INDEX IF NOT EXISTS idx_sponsor_assignments_active ON sponsor_assignments(active, client_id);

CREATE TABLE IF NOT EXISTS sponsor_impressions (
    day         TEXT NOT NULL,
    sponsor_id  TEXT NOT NULL,
    client_id   TEXT NOT NULL,
    impressions INTEGER NOT NULL DEFAULT 0,
    first_seen  INTEGER NOT NULL,
    last_seen   INTEGER NOT NULL,
    PRIMARY KEY (day, sponsor_id, client_id)
);
CREATE INDEX IF NOT EXISTS idx_sponsor_impressions_day ON sponsor_impressions(day);
CREATE INDEX IF NOT EXISTS idx_sponsor_impressions_sponsor ON sponsor_impressions(sponsor_id);
