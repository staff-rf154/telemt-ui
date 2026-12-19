package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration sourced from the environment.
type Config struct {
	ListenAddr string

	DBPath    string
	SecretKey string
	TOTPKey   string

	BaseURL        string
	AllowedCIDRs   []string
	TrustedProxies []string

	CollectInterval time.Duration
	Retention       time.Duration
	SessionTTL      time.Duration
	BackupDir       string
	DockerSocket    string

	TelemtTimeout        time.Duration
	TelemtRestartTimeout time.Duration

	GeoIPCity              string
	GeoIPASN               string
	GeoIPDir               string
	GeoIPBundledDir        string
	GeoIPUpdateURL         string
	GeoIPUpdateFallbackURL string
	GeoIPUpdateInterval    time.Duration
	LogLevel               string

	TelemtAPIURL        string
	TelemtAPIToken      string
	TelemtConfigPath    string
	TelemtContainerName string
	TelemtRestartMode   string

	PublicHost      string
	PublicPort      int
	TelemtTLSDomain string

	TLSCert string
	TLSKey  string
	TLSDir  string
}

// Load reads configuration from environment variables, applying safe defaults.
func Load() (*Config, error) {
	c := &Config{
		ListenAddr:             env("TELEMT_UI_LISTEN", "TGADMIN_LISTEN", ":8080"),
		DBPath:                 env("TELEMT_UI_DB_PATH", "TGADMIN_DB_PATH", "./data/telemt-ui.db"),
		SecretKey:              env("TELEMT_UI_SECRET_KEY", "TGADMIN_SECRET_KEY", ""),
		TOTPKey:                env("TELEMT_UI_TOTP_KEY", "TGADMIN_TOTP_KEY", ""),
		BaseURL:                env("TELEMT_UI_BASE_URL", "TGADMIN_BASE_URL", ""),
		AllowedCIDRs:           envList("TELEMT_UI_ALLOWED_CIDRS", "TGADMIN_ALLOWED_CIDRS", "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"),
		TrustedProxies:         envList("TELEMT_UI_TRUSTED_PROXIES", "TGADMIN_TRUSTED_PROXIES", ""),
		CollectInterval:        envDuration("TELEMT_UI_COLLECT_INTERVAL", "TGADMIN_COLLECT_INTERVAL", time.Minute),
		Retention:              envDuration("TELEMT_UI_RETENTION", "TGADMIN_RETENTION", 720*time.Hour),
		SessionTTL:             envDuration("TELEMT_UI_SESSION_TTL", "TGADMIN_SESSION_TTL", 7*24*time.Hour),
		BackupDir:              env("TELEMT_UI_BACKUP_DIR", "TGADMIN_BACKUP_DIR", "./data/backups"),
		DockerSocket:           env("TELEMT_UI_DOCKER_SOCKET", "TGADMIN_DOCKER_SOCKET", "/var/run/docker.sock"),
		TelemtTimeout:          envDuration("TELEMT_UI_TELEMT_TIMEOUT", "TGADMIN_TELEMT_TIMEOUT", 10*time.Second),
		TelemtRestartTimeout:   envDuration("TELEMT_UI_TELEMT_RESTART_TIMEOUT", "TGADMIN_TELEMT_RESTART_TIMEOUT", 60*time.Second),
		GeoIPCity:              env("TELEMT_UI_GEOIP_CITY", "TGADMIN_GEOIP_CITY", ""),
		GeoIPASN:               env("TELEMT_UI_GEOIP_ASN", "TGADMIN_GEOIP_ASN", ""),
		GeoIPDir:               env("TELEMT_UI_GEOIP_DIR", "TGADMIN_GEOIP_DIR", "/var/lib/telemt-ui/geoip"),
		GeoIPBundledDir:        env("TELEMT_UI_GEOIP_BUNDLED_DIR", "TGADMIN_GEOIP_BUNDLED_DIR", "/usr/share/telemt-ui/geoip"),
		GeoIPUpdateURL:         env("TELEMT_UI_GEOIP_UPDATE_URL", "TGADMIN_GEOIP_UPDATE_URL", "https://github.com/sapics/ip-location-db/releases/download/latest"),
		GeoIPUpdateFallbackURL: env("TELEMT_UI_GEOIP_UPDATE_FALLBACK_URL", "TGADMIN_GEOIP_UPDATE_FALLBACK_URL", ""),
		GeoIPUpdateInterval:    envDuration("TELEMT_UI_GEOIP_UPDATE_INTERVAL", "TGADMIN_GEOIP_UPDATE_INTERVAL", 24*time.Hour),
		LogLevel:               env("TELEMT_UI_LOG_LEVEL", "TGADMIN_LOG_LEVEL", "info"),
		TelemtAPIURL:           env("TELEMT_API_URL", "", "http://telemt:9091"),
		TelemtAPIToken:         env("TELEMT_API_TOKEN", "", ""),
		TelemtConfigPath:       env("TELEMT_CONFIG_PATH", "", "/etc/telemt/telemt.toml"),
		TelemtContainerName:    env("TELEMT_CONTAINER_NAME", "", "telemt"),
		TelemtRestartMode:      env("TELEMT_RESTART_MODE", "", "docker"),
		PublicHost:             env("TELEMT_PUBLIC_HOST", "", ""),
		PublicPort:             envInt("TELEMT_PUBLIC_PORT", "", 443),
		TelemtTLSDomain:        env("TELEMT_TLS_DOMAIN", "", ""),
		TLSCert:                env("TELEMT_UI_TLS_CERT", "TGADMIN_TLS_CERT", ""),
		TLSKey:                 env("TELEMT_UI_TLS_KEY", "TGADMIN_TLS_KEY", ""),
		TLSDir:                 env("TELEMT_UI_TLS_DIR", "TGADMIN_TLS_DIR", "/var/lib/telemt-ui/tls"),
	}
	c.DBPath = resolveDBPath(c.DBPath)

	if c.DBPath == "" {
		return nil, fmt.Errorf("TELEMT_UI_DB_PATH must not be empty")
	}
	if c.ListenAddr == "" {
		return nil, fmt.Errorf("TELEMT_UI_LISTEN must not be empty")
	}
	if c.CollectInterval <= 0 {
		return nil, fmt.Errorf("TELEMT_UI_COLLECT_INTERVAL must be positive")
	}
	if c.Retention <= 0 {
		return nil, fmt.Errorf("TELEMT_UI_RETENTION must be positive")
	}
	if c.SessionTTL <= 0 {
		return nil, fmt.Errorf("TELEMT_UI_SESSION_TTL must be positive")
	}
	if c.GeoIPUpdateInterval < 0 {
		return nil, fmt.Errorf("TELEMT_UI_GEOIP_UPDATE_INTERVAL must not be negative")
	}
	if c.PublicPort < 1 || c.PublicPort > 65535 {
		return nil, fmt.Errorf("TELEMT_PUBLIC_PORT must be in 1..65535")
	}
	for _, cidr := range c.AllowedCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return nil, fmt.Errorf("invalid TELEMT_UI_ALLOWED_CIDRS entry %q: %w", cidr, err)
		}
	}
	for _, cidr := range c.TrustedProxies {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return nil, fmt.Errorf("invalid TELEMT_UI_TRUSTED_PROXIES entry %q: %w", cidr, err)
		}
	}
	switch c.TelemtRestartMode {
	case "docker", "sidecar", "watcher":
	default:
		return nil, fmt.Errorf("invalid TELEMT_RESTART_MODE %q", c.TelemtRestartMode)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, fmt.Errorf("TELEMT_UI_TLS_CERT and TELEMT_UI_TLS_KEY must be set together")
	}
	return c, nil
}

func env(key, legacy, def string) string {
	if v, ok := lookupEnv(key); ok {
		return v
	}
	if v, ok := lookupEnv(legacy); ok {
		return v
	}
	return def
}

func lookupEnv(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v), true
	}
	return "", false
}

func envList(key, legacy, def string) []string {
	raw := env(key, legacy, def)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func envInt(key, legacy string, def int) int {
	raw := env(key, legacy, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func envDuration(key, legacy string, def time.Duration) time.Duration {
	raw := env(key, legacy, "")
	if raw == "" {
		return def
	}
	if d, err := time.ParseDuration(raw); err == nil {
		return d
	}
	if n, err := strconv.Atoi(raw); err == nil {
		return time.Duration(n) * time.Second
	}
	return def
}

// resolveDBPath keeps the old tgadmin.db file when the new default file does
// not exist yet, so existing installations keep their data after the rename.
func resolveDBPath(path string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if strings.HasSuffix(path, "telemt-ui.db") {
		legacy := strings.TrimSuffix(path, "telemt-ui.db") + "tgadmin.db"
		if _, err := os.Stat(legacy); err == nil {
			return legacy
		}
	}
	return path
}
