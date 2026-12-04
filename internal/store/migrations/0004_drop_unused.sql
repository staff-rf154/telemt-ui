-- Removed in 009: settings are served by the telemt Control API only.
DROP TABLE IF EXISTS ip_countries;
DROP TABLE IF EXISTS ui_webauthn;
DROP TABLE IF EXISTS secrets;

-- Removed in 009: risk scoring UI/API was deleted.
DROP TABLE IF EXISTS risk_events;
DROP TABLE IF EXISTS risk_thresholds;
