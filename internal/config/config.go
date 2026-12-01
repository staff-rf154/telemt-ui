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

	GeoIPCity string
	GeoIPASN  string
	LogLevel  string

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
}

// Load reads configuration from environment variables, applying safe defaults.
func Load() (*Config, error) {
	c := &Config{
		ListenAddr:           env("TGADMIN_LISTEN", ":8080"),
		DBPath:               env("TGADMIN_DB_PATH", "./data/tgadmin.db"),
		SecretKey:            env("TGADMIN_SECRET_KEY", ""),
		TOTPKey:              env("TGADMIN_TOTP_KEY", ""),
		BaseURL:              env("TGADMIN_BASE_URL", ""),
		AllowedCIDRs:         envList("TGADMIN_ALLOWED_CIDRS", "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"),
		TrustedProxies:       envList("TGADMIN_TRUSTED_PROXIES", ""),
		CollectInterval:      envDuration("TGADMIN_COLLECT_INTERVAL", time.Minute),
		Retention:            envDuration("TGADMIN_RETENTION", 720*time.Hour),
		SessionTTL:           envDuration("TGADMIN_SESSION_TTL", 7*24*time.Hour),
		BackupDir:            env("TGADMIN_BACKUP_DIR", "./data/backups"),
		DockerSocket:         env("TGADMIN_DOCKER_SOCKET", "/var/run/docker.sock"),
		TelemtTimeout:        envDuration("TGADMIN_TELEMT_TIMEOUT", 10*time.Second),
		TelemtRestartTimeout: envDuration("TGADMIN_TELEMT_RESTART_TIMEOUT", 60*time.Second),
		GeoIPCity:            env("TGADMIN_GEOIP_CITY", ""),
		GeoIPASN:             env("TGADMIN_GEOIP_ASN", ""),
		LogLevel:             env("TGADMIN_LOG_LEVEL", "info"),
		TelemtAPIURL:         env("TELEMT_API_URL", "http://telemt:9091"),
		TelemtAPIToken:       env("TELEMT_API_TOKEN", ""),
		TelemtConfigPath:     env("TELEMT_CONFIG_PATH", "/etc/telemt/telemt.toml"),
		TelemtContainerName:  env("TELEMT_CONTAINER_NAME", "telemt"),
		TelemtRestartMode:    env("TELEMT_RESTART_MODE", "docker"),
		PublicHost:           env("TELEMT_PUBLIC_HOST", ""),
		PublicPort:           envInt("TELEMT_PUBLIC_PORT", 443),
		TelemtTLSDomain:      env("TELEMT_TLS_DOMAIN", ""),
		TLSCert:              env("TGADMIN_TLS_CERT", ""),
		TLSKey:               env("TGADMIN_TLS_KEY", ""),
	}

	if c.DBPath == "" {
		return nil, fmt.Errorf("TGADMIN_DB_PATH must not be empty")
	}
	if c.ListenAddr == "" {
		return nil, fmt.Errorf("TGADMIN_LISTEN must not be empty")
	}
	if c.CollectInterval <= 0 {
		return nil, fmt.Errorf("TGADMIN_COLLECT_INTERVAL must be positive")
	}
	if c.Retention <= 0 {
		return nil, fmt.Errorf("TGADMIN_RETENTION must be positive")
	}
	if c.SessionTTL <= 0 {
		return nil, fmt.Errorf("TGADMIN_SESSION_TTL must be positive")
	}
	if c.PublicPort < 1 || c.PublicPort > 65535 {
		return nil, fmt.Errorf("TELEMT_PUBLIC_PORT must be in 1..65535")
	}
	for _, cidr := range c.AllowedCIDRs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return nil, fmt.Errorf("invalid TGADMIN_ALLOWED_CIDRS entry %q: %w", cidr, err)
		}
	}
	for _, cidr := range c.TrustedProxies {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return nil, fmt.Errorf("invalid TGADMIN_TRUSTED_PROXIES entry %q: %w", cidr, err)
		}
	}
	switch c.TelemtRestartMode {
	case "docker", "sidecar", "watcher":
	default:
		return nil, fmt.Errorf("invalid TELEMT_RESTART_MODE %q", c.TelemtRestartMode)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, fmt.Errorf("TGADMIN_TLS_CERT and TGADMIN_TLS_KEY must be set together")
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return def
}

func envList(key, def string) []string {
	raw := env(key, def)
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

func envInt(key string, def int) int {
	raw := env(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func envDuration(key string, def time.Duration) time.Duration {
	raw := env(key, "")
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
