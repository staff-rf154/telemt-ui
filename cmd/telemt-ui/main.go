package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/backups"
	"github.com/staff-rf154/telemt-ui/internal/cli"
	"github.com/staff-rf154/telemt-ui/internal/collector"
	"github.com/staff-rf154/telemt-ui/internal/config"
	"github.com/staff-rf154/telemt-ui/internal/container"
	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/httpapi"
	"github.com/staff-rf154/telemt-ui/internal/maintenance"
	"github.com/staff-rf154/telemt-ui/internal/metrics"
	"github.com/staff-rf154/telemt-ui/internal/secretbox"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
	"github.com/staff-rf154/telemt-ui/internal/telemtconfig"
	"github.com/staff-rf154/telemt-ui/internal/tlscert"
	"github.com/staff-rf154/telemt-ui/internal/version"
	"github.com/staff-rf154/telemt-ui/internal/web"
	"github.com/staff-rf154/telemt-ui/internal/webhook"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.LUTC)

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "user":
			os.Exit(cli.UserMain(os.Args[2:], os.Stdout, os.Stderr, logger))
		case "version", "--version", "-v":
			fmt.Println(version.Version)
			return
		case "healthcheck":
			if err := healthcheck(); err != nil {
				fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
				os.Exit(1)
			}
			return
		case "serve":
			// fall through
		case "help", "--help", "-h":
			printUsage()
			return
		default:
			fmt.Fprintf(os.Stderr, "неизвестная команда %q\n\n", os.Args[1])
			printUsage()
			os.Exit(2)
		}
	}

	if err := serve(logger); err != nil {
		logger.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprint(os.Stdout, `telemt-ui

Использование:
  telemt-ui serve                 запустить веб-интерфейс
  telemt-ui user add <username>   создать пользователя
  telemt-ui user list             список пользователей
  telemt-ui healthcheck           проверить /healthz
  telemt-ui version               версия

Переменные окружения описаны в .env.example и docs/STORAGE.md.
`)
}

func healthcheck() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.ListenAddr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	schemes := []string{"https"}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // self-signed health probe
		},
	}
	addr := net.JoinHostPort(host, port)
	var lastErr error
	for _, scheme := range schemes {
		resp, err := client.Get(fmt.Sprintf("%s://%s/healthz", scheme, addr))
		if err != nil {
			lastErr = err
			continue
		}
		status := resp.StatusCode
		resp.Body.Close()
		if status != http.StatusOK {
			lastErr = fmt.Errorf("unexpected status %s", resp.Status)
			continue
		}
		return nil
	}
	return lastErr
}

func serve(logger *log.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if applied, err := store.ApplyPendingRestore(cfg.DBPath, logger.Printf); err != nil {
		return fmt.Errorf("store restore: %w", err)
	} else if applied {
		logger.Printf("restore: database replaced from backup")
	}
	if err := backups.MigrateLegacy(cfg.BackupDir, logger.Printf); err != nil {
		logger.Printf("backups: migrate legacy: %v", err)
	}

	st, err := store.Open(ctx, cfg.DBPath, store.Options{Logf: logger.Printf})
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if cfg.SecretKey == "" {
		return errors.New("TELEMT_UI_SECRET_KEY is required")
	}
	secrets, err := secretbox.New(cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("secret key: %w", err)
	}
	totpKey := cfg.TOTPKey
	if totpKey == "" {
		totpKey = cfg.SecretKey
	}
	totpBox, err := secretbox.New(totpKey)
	if err != nil {
		return fmt.Errorf("totp key: %w", err)
	}
	if err := st.ReplaceSchema(ctx, telemtconfig.StoreParams()); err != nil {
		return fmt.Errorf("schema seed: %w", err)
	}
	applyTLSFromStore(ctx, st, cfg, logger)

	apiURL, token := cfg.TelemtAPIURL, cfg.TelemtAPIToken
	if ts, err := st.GetTelemtSettings(ctx); err == nil {
		if ts.APIURL != "" {
			apiURL = ts.APIURL
		}
		if len(ts.TokenEnc) > 0 {
			if plain, err := secrets.DecryptString(ts.TokenEnc); err == nil && plain != "" {
				token = plain
			}
		}
	}
	telemtClient := telemtclient.New(apiURL, token, cfg.TelemtTimeout)
	var ctl *container.Client
	if cfg.TelemtRestartMode == "docker" {
		ctl = container.New(cfg.DockerSocket, cfg.TelemtContainerName)
	} else {
		ctl = container.New("", "")
	}
	resolveGeoPaths := func() geo.Paths {
		return geo.ResolvePaths(cfg.GeoIPDir, cfg.GeoIPCity, cfg.GeoIPASN, cfg.GeoIPBundledDir)
	}
	geoPaths := resolveGeoPaths()
	logger.Printf("geoip: city=%s city_ipv4=%s city_ipv6=%s asn=%s", geoPaths.City, geoPaths.CityV4, geoPaths.CityV6, geoPaths.ASN)
	geoResolver := geo.New(geoPaths, logger.Printf)
	geoUpdateSource, geoUpdateFallback, geoUpdateInterval := cfg.GeoIPUpdateURL, cfg.GeoIPUpdateFallbackURL, cfg.GeoIPUpdateInterval
	if gs, err := st.GetGeoIPUpdateSettings(ctx); err == nil {
		geoUpdateSource = gs.Source
		geoUpdateFallback = gs.FallbackSource
		geoUpdateInterval = time.Duration(gs.IntervalSeconds) * time.Second
	} else if !errors.Is(err, store.ErrNotFound) {
		logger.Printf("geoip: read update settings: %v", err)
	}
	geoUpdater := geo.NewUpdater(
		geoUpdateSource, geoUpdateFallback, geo.AutoDir(cfg.GeoIPDir),
		geoUpdateInterval, logger.Printf,
		func(_ geo.Paths) error {
			if err := geoResolver.Reload(resolveGeoPaths()); err != nil {
				return err
			}
			if n, err := st.RefreshIPGeo(ctx, func(ip string) store.GeoInfo {
				info := geoResolver.Lookup(ip)
				return store.GeoInfo{
					CountryCode: info.CountryCode,
					CountryName: info.CountryName,
					ASN:         info.ASN,
					Operator:    info.Operator,
					Latitude:    info.Latitude,
					Longitude:   info.Longitude,
				}
			}); err != nil {
				logger.Printf("geoip update: refresh history: %v", err)
			} else if n > 0 {
				logger.Printf("geoip update: enriched %d IPs", n)
			}
			return nil
		},
	)
	m := metrics.New()
	hooks := webhook.New(st, secrets, m, logger)
	coll := collector.New(st, telemtClient, geoResolver, m, logger, cfg.CollectInterval)

	restartCh := make(chan struct{}, 1)
	maint := maintenance.New(st, telemtClient, logger, cfg.BackupDir)

	api := httpapi.New(httpapi.Options{
		Config: cfg, Store: st, Logger: logger, Secrets: secrets, TOTPBox: totpBox,
		Telemt: telemtClient, Container: ctl, Geo: geoResolver, GeoUpdater: geoUpdater,
		Collector: coll, Webhooks: hooks, Metrics: m, Maintain: maint, Version: version.Version,
		Restart: func() {
			select {
			case restartCh <- struct{}{}:
			default:
			}
		},
	})

	srv := web.New(cfg, st, logger, api.Handler(), m.Handler(st.Gatherer()))
	go hooks.Start(ctx)
	go coll.Start(ctx)
	go maint.Start(ctx)
	geoUpdater.Start(ctx)
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			_ = coll.RunOnce(ctx)
		}
	}()
	runErr := make(chan error, 1)
	go func() { runErr <- srv.Run(ctx) }()

	select {
	case err := <-runErr:
		if err != nil {
			logger.Printf("web: %v", err)
		}
	case <-restartCh:
		logger.Printf("restore: restarting web")
		stop()
		if err := <-runErr; err != nil {
			logger.Printf("web: %v", err)
		}
	case <-ctx.Done():
		logger.Printf("shutdown: signal received")
		if err := <-runErr; err != nil {
			logger.Printf("web: %v", err)
		}
	}

	closeCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := st.Close(closeCtx); err != nil {
		return fmt.Errorf("store close: %w", err)
	}
	logger.Printf("shutdown: complete")
	return nil
}

// applyTLSFromStore applies the TLS mode saved from the UI. The panel always
// listens over HTTPS: mode "none" and missing custom files fall back to a
// self-signed certificate, and env values are kept when no DB mode is set.
func applyTLSFromStore(ctx context.Context, st *store.Store, cfg *config.Config, logger *log.Logger) {
	mode, err := st.GetSetting(ctx, "tls.mode")
	if err != nil {
		mode = ""
	}
	ensureSelfSigned := func() {
		cert, key := tlscert.Paths(cfg.TLSDir, "selfsigned")
		if err := tlscert.EnsureSelfSigned(cert, key, cfg.PublicHost); err != nil {
			logger.Printf("tls: self-signed certificate: %v", err)
			return
		}
		cfg.TLSCert, cfg.TLSKey = cert, key
	}
	switch strings.TrimSpace(mode) {
	case "custom":
		cert, key := tlscert.Paths(cfg.TLSDir, "custom")
		if _, err := os.Stat(cert); err != nil {
			logger.Printf("tls: custom certificate not found, using self-signed: %v", err)
			ensureSelfSigned()
			return
		}
		if _, err := os.Stat(key); err != nil {
			logger.Printf("tls: custom key not found, using self-signed: %v", err)
			ensureSelfSigned()
			return
		}
		cfg.TLSCert, cfg.TLSKey = cert, key
	case "selfsigned", "none":
		ensureSelfSigned()
	default:
		if cfg.TLSCert != "" && cfg.TLSKey != "" {
			return
		}
		ensureSelfSigned()
	}
}
