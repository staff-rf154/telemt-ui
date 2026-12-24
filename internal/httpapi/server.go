// Package httpapi implements the telemt-ui REST API.
package httpapi

import (
	"log"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/collector"
	"github.com/staff-rf154/telemt-ui/internal/config"
	"github.com/staff-rf154/telemt-ui/internal/container"
	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/maintenance"
	"github.com/staff-rf154/telemt-ui/internal/metrics"
	"github.com/staff-rf154/telemt-ui/internal/secretbox"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
	"github.com/staff-rf154/telemt-ui/internal/webhook"
)

// Options are the server dependencies.
type Options struct {
	Config     *config.Config
	Store      *store.Store
	Logger     *log.Logger
	Secrets    *secretbox.Box
	TOTPBox    *secretbox.Box
	Telemt     *telemtclient.Client
	Container  *container.Client
	Geo        *geo.Resolver
	GeoUpdater *geo.Updater
	Collector  *collector.Collector
	Webhooks   *webhook.Dispatcher
	Metrics    *metrics.Metrics
	Maintain   *maintenance.Runner
	Version    string
	Restart    func()
}

// Server serves the REST API.
type Server struct {
	cfg        *config.Config
	store      *store.Store
	log        *log.Logger
	secrets    *secretbox.Box
	totpBox    *secretbox.Box
	telemt     *telemtclient.Client
	container  *container.Client
	geo        *geo.Resolver
	geoUpdater *geo.Updater
	collector  *collector.Collector
	webhooks   *webhook.Dispatcher
	metrics    *metrics.Metrics
	maint      *maintenance.Runner
	version    string
	restart    func()

	allowed []netip.Prefix
	trusted []netip.Prefix

	tlsMu      sync.Mutex
	tlsDomain  string
	tlsEnabled bool
	tlsFetched time.Time
	tlsValid   bool

	reverseMu    sync.Mutex
	reverseCache map[string]reverseAddress
	reverseURL   string
}

// New creates the API server.
func New(opts Options) *Server {
	s := &Server{
		cfg:        opts.Config,
		store:      opts.Store,
		log:        opts.Logger,
		secrets:    opts.Secrets,
		totpBox:    opts.TOTPBox,
		telemt:     opts.Telemt,
		container:  opts.Container,
		geo:        opts.Geo,
		geoUpdater: opts.GeoUpdater,
		collector:  opts.Collector,
		webhooks:   opts.Webhooks,
		metrics:    opts.Metrics,
		maint:      opts.Maintain,
		version:    opts.Version,
		restart:    opts.Restart,
	}
	if s.log == nil {
		s.log = log.Default()
	}
	s.allowed = parsePrefixes(s.cfg.AllowedCIDRs, s.log, "TELEMT_UI_ALLOWED_CIDRS")
	s.trusted = parsePrefixes(s.cfg.TrustedProxies, s.log, "TELEMT_UI_TRUSTED_PROXIES")
	return s
}

func parsePrefixes(raw []string, logger *log.Logger, name string) []netip.Prefix {
	var out []netip.Prefix
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			if addr, e := netip.ParseAddr(item); e == nil {
				p = netip.PrefixFrom(addr, addr.BitLen())
			} else {
				logger.Printf("httpapi: ignoring invalid %s entry %q: %v", name, item, err)
				continue
			}
		}
		out = append(out, p.Masked())
	}
	return out
}

// Handler builds the API router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/setup", s.handleSetup)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.Handle("POST /api/auth/logout", s.requireAuth(s.handleLogout))
	mux.Handle("GET /api/auth/me", s.requireAuth(s.handleMe))
	mux.Handle("GET /api/auth/sessions", s.requireAuth(s.handleMySessions))
	mux.Handle("POST /api/auth/password", s.requireAuth(s.handleChangePassword))

	mux.Handle("GET /api/auth/totp", s.requireAuth(s.handleTOTPStatus))
	mux.Handle("POST /api/auth/totp/setup", s.requireAuth(s.handleTOTPSetup))
	mux.Handle("POST /api/auth/totp/enable", s.requireAuth(s.handleTOTPEnable))
	mux.Handle("POST /api/auth/totp/disable", s.requireAuth(s.handleTOTPDisable))

	mux.Handle("GET /api/users", s.requireAdmin(s.handleListUsers))
	mux.Handle("POST /api/users", s.requireAdmin(s.handleCreateUser))
	mux.Handle("PUT /api/users/{id}", s.requireAdmin(s.handleUpdateUser))
	mux.Handle("DELETE /api/users/{id}", s.requireAdmin(s.handleDeleteUser))
	mux.Handle("POST /api/users/{id}/password", s.requireAdmin(s.handleResetUserPassword))
	mux.Handle("GET /api/users/{id}/sessions", s.requireAdmin(s.handleUserSessions))

	mux.Handle("GET /api/settings/telemt", s.requireAuth(s.handleGetTelemtSettings))
	mux.Handle("PUT /api/settings/telemt", s.requireAdmin(s.handleSetTelemtSettings))
	mux.Handle("POST /api/settings/telemt/check", s.requireAdmin(s.handleCheckTelemt))
	mux.Handle("GET /api/settings/links", s.requireAuth(s.handleGetLinkSettings))
	mux.Handle("PUT /api/settings/links", s.requireAdmin(s.handleSetLinkSettings))
	mux.Handle("GET /api/settings/privacy", s.requireAuth(s.handleGetPrivacy))
	mux.Handle("PUT /api/settings/privacy", s.requireAdmin(s.handleSetPrivacy))
	mux.Handle("GET /api/settings/tls", s.requireAuth(s.handleGetTLSSettings))
	mux.Handle("PUT /api/settings/tls", s.requireAdmin(s.handleSetTLSSettings))
	mux.Handle("POST /api/settings/tls/upload", s.requireAdmin(s.handleUploadTLS))
	mux.Handle("GET /api/settings/geoip", s.requireAuth(s.handleGetGeoIP))
	mux.Handle("PUT /api/settings/geoip/update", s.requireAdmin(s.handleSetGeoIPUpdate))
	mux.Handle("POST /api/settings/geoip/check", s.requireAdmin(s.handleCheckGeoIP))
	mux.Handle("POST /api/settings/geoip/upload", s.requireAdmin(s.handleUploadGeoIP))

	mux.Handle("GET /api/map/points", s.requireAuth(s.handleMapPoints))
	mux.Handle("GET /api/map/address", s.requireAuth(s.handleMapAddress))

	mux.Handle("GET /api/telemt/status", s.requireAuth(s.handleTelemtStatus))
	mux.Handle("POST /api/telemt/restart", s.requireAdmin(s.handleTelemtRestart))
	mux.Handle("GET /api/telemt/config", s.requireAuth(s.handleGetConfig))
	mux.Handle("GET /api/telemt/config/schema", s.requireAuth(s.handleGetConfigSchema))
	mux.Handle("PUT /api/telemt/config", s.requireAdmin(s.handlePutConfig))
	mux.Handle("GET /api/telemt/config/history", s.requireAuth(s.handleConfigHistory))
	mux.Handle("POST /api/telemt/config/rollback", s.requireAdmin(s.handleConfigRollback))
	mux.Handle("GET /api/telemt/config/export", s.requireAuth(s.handleConfigExport))
	mux.Handle("POST /api/telemt/config/import", s.requireAdmin(s.handleConfigImport))
	mux.Handle("GET /api/telemt/users", s.requireAuth(s.handleTelemtUsers))

	mux.Handle("GET /api/clients", s.requireAuth(s.handleListClients))
	mux.Handle("POST /api/clients", s.requireAdmin(s.handleCreateClient))
	mux.Handle("GET /api/clients/export.csv", s.requireAdmin(s.handleExportClients))
	mux.Handle("POST /api/clients/import", s.requireAdmin(s.handleImportClients))
	mux.Handle("POST /api/clients/bulk", s.requireAdmin(s.handleBulkClients))
	mux.Handle("GET /api/clients/{id}", s.requireAuth(s.handleGetClient))
	mux.Handle("PUT /api/clients/{id}", s.requireAdmin(s.handleUpdateClient))
	mux.Handle("DELETE /api/clients/{id}", s.requireAdmin(s.handleDeleteClient))
	mux.Handle("GET /api/clients/{id}/link", s.requireAdmin(s.handleClientLink))
	mux.Handle("GET /api/clients/{id}/secret", s.requireAdmin(s.handleClientSecret))
	mux.Handle("POST /api/clients/{id}/rotate", s.requireAdmin(s.handleClientRotate))
	mux.Handle("POST /api/clients/{id}/enable", s.requireAdmin(s.handleClientEnable))
	mux.Handle("POST /api/clients/{id}/disable", s.requireAdmin(s.handleClientDisable))
	mux.Handle("POST /api/clients/{id}/reset-quota", s.requireAdmin(s.handleClientResetQuota))
	mux.Handle("GET /api/clients/{id}/ips", s.requireAuth(s.handleClientIPs))
	mux.Handle("GET /api/clients/{id}/traffic", s.requireAuth(s.handleClientTraffic))
	mux.Handle("GET /api/clients/{id}/audit", s.requireAuth(s.handleClientAudit))

	mux.Handle("GET /api/audit", s.requireAdmin(s.handleAudit))
	mux.Handle("GET /api/audit/export.csv", s.requireAdmin(s.handleAuditExport))

	mux.Handle("GET /api/webhooks", s.requireAdmin(s.handleListWebhooks))
	mux.Handle("POST /api/webhooks", s.requireAdmin(s.handleCreateWebhook))
	mux.Handle("PUT /api/webhooks/{id}", s.requireAdmin(s.handleUpdateWebhook))
	mux.Handle("DELETE /api/webhooks/{id}", s.requireAdmin(s.handleDeleteWebhook))
	mux.Handle("POST /api/webhooks/{id}/test", s.requireAdmin(s.handleTestWebhook))
	mux.Handle("GET /api/webhooks/log", s.requireAdmin(s.handleWebhookLog))

	mux.Handle("GET /api/backups", s.requireAdmin(s.handleGetBackups))
	mux.Handle("PUT /api/backups", s.requireAdmin(s.handleSetBackups))
	mux.Handle("POST /api/backups/run", s.requireAdmin(s.handleRunBackup))
	mux.Handle("GET /api/backups/download", s.requireAdmin(s.handleDownloadBackup))
	mux.Handle("POST /api/backups/restore", s.requireAdmin(s.handleRestoreBackup))
	mux.Handle("POST /api/backups/upload", s.requireAdmin(s.handleUploadBackup))
	mux.Handle("GET /api/quota/reset", s.requireAdmin(s.handleGetQuotaReset))
	mux.Handle("PUT /api/quota/reset", s.requireAdmin(s.handleSetQuotaReset))
	mux.Handle("POST /api/quota/reset/run", s.requireAdmin(s.handleRunQuotaReset))

	mux.Handle("GET /api/sponsors", s.requireAuth(s.handleListSponsors))
	mux.Handle("POST /api/sponsors", s.requireAdmin(s.handleCreateSponsor))
	mux.Handle("GET /api/sponsors/settings", s.requireAuth(s.handleGetSponsorSettings))
	mux.Handle("PUT /api/sponsors/settings", s.requireAdmin(s.handleSetSponsorSettings))
	mux.Handle("POST /api/sponsors/rotate", s.requireAdmin(s.handleRotateSponsors))
	mux.Handle("GET /api/sponsors/assignments", s.requireAuth(s.handleSponsorAssignments))
	mux.Handle("GET /api/sponsors/impressions", s.requireAuth(s.handleSponsorImpressions))
	mux.Handle("GET /api/sponsors/stats", s.requireAuth(s.handleSponsorStats))
	mux.Handle("PUT /api/sponsors/{id}", s.requireAdmin(s.handleUpdateSponsor))
	mux.Handle("DELETE /api/sponsors/{id}", s.requireAdmin(s.handleDeleteSponsor))

	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": s.version})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "Метод API не найден")
	})

	handler := http.Handler(mux)
	if s.metrics != nil {
		handler = s.metricsMiddleware(handler)
	}
	handler = s.cidrMiddleware(handler)
	handler = s.recoverMiddleware(handler)
	handler = s.apiHeaders(handler)

	metricsHandler := s.metricsHandler()
	if metricsHandler != nil {
		mux.Handle("GET /metrics", metricsHandler)
	}
	return handler
}

func (s *Server) metricsHandler() http.Handler {
	if s.metrics != nil && s.store != nil {
		return s.metrics.Handler(s.store.Gatherer())
	}
	if s.store != nil {
		return s.store.MetricsHandler()
	}
	return nil
}

// DefaultSessionTTL is used when config is zero.
func (s *Server) sessionTTL() time.Duration {
	if s.cfg != nil && s.cfg.SessionTTL > 0 {
		return s.cfg.SessionTTL
	}
	return 7 * 24 * time.Hour
}
