DROP INDEX IF EXISTS idx_ip_history_client_ip;
CREATE INDEX IF NOT EXISTS idx_ip_history_client_ip_last ON ip_history(client_id, ip, last_seen, id);
