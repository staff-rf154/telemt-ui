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
	scheme := "http"
	if cfg.TLSCert != "" && cfg.TLSKey != "" {
		scheme = "https"
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // self-signed health probe
		},
	}
	resp, err := client.Get(fmt.Sprintf("%s://%s/healthz", scheme, net.JoinHostPort(host, port)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}
	return nil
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
	geoResolver := geo.New(cfg.GeoIPCity, cfg.GeoIPASN, logger.Printf)
	m := metrics.New()
	hooks := webhook.New(st, secrets, m, logger)
	coll := collector.New(st, telemtClient, geoResolver, m, logger, cfg.CollectInterval)

	restartCh := make(chan struct{}, 1)

	api := httpapi.New(httpapi.Options{
		Config: cfg, Store: st, Logger: logger, Secrets: secrets, TOTPBox: totpBox,
		Telemt: telemtClient, Container: ctl, Geo: geoResolver, Collector: coll,
		Webhooks: hooks, Metrics: m, Version: version.Version,
		Restart: func() {
			select {
			case restartCh <- struct{}{}:
			default:
			}
		},
	})

	srv := web.New(cfg, st, logger, api.Handler(), m.Handler(st.Gatherer()))
	maint := maintenance.New(st, telemtClient, logger, cfg.BackupDir)
	go hooks.Start(ctx)
	go coll.Start(ctx)
	go maint.Start(ctx)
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
