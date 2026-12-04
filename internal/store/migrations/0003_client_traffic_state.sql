-- 0003_client_traffic_state.sql — последний total_octets telemt по клиенту.
CREATE TABLE IF NOT EXISTS client_traffic_state (
    client_id    TEXT PRIMARY KEY REFERENCES clients(id) ON DELETE CASCADE,
    total_octets INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL
);
