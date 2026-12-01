// Package collector periodically imports telemt statistics into SQLite.
package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/metrics"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

// Notifier receives collector events.
type Notifier interface {
	Notify(ctx context.Context, event string, data any)
}

// Status is the collector state for the UI.
type Status struct {
	Running       bool       `json:"running"`
	LastSuccessAt *time.Time `json:"last_success_at,omitempty"`
	LastErrorAt   *time.Time `json:"last_error_at,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
}

// Collector polls the telemt API.
type Collector struct {
	store   *store.Store
	client  *telemtclient.Client
	geo     *geo.Resolver
	metrics *metrics.Metrics
	notify  Notifier
	log     *log.Logger
	every   time.Duration

	mu        sync.RWMutex
	lastOK    time.Time
	lastErrAt time.Time
	lastErr   string

	running atomic.Bool

	riskMu   sync.Mutex
	lastRisk map[string]time.Time
}

// New creates a collector.
func New(st *store.Store, client *telemtclient.Client, resolver *geo.Resolver, m *metrics.Metrics, notify Notifier, logger *log.Logger, every time.Duration) *Collector {
	if every <= 0 {
		every = time.Minute
	}
	return &Collector{
		store:    st,
		client:   client,
		geo:      resolver,
		metrics:  m,
		notify:   notify,
		log:      logger,
		every:    every,
		lastRisk: make(map[string]time.Time),
	}
}

// Start runs the collector and cleanup loops until ctx is cancelled.
func (c *Collector) Start(ctx context.Context) {
	go c.cleanupLoop(ctx)
	ticker := time.NewTicker(c.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = c.RunOnce(ctx)
		}
	}
}

func (c *Collector) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := c.store.CleanupExpiredSessions(ctx, time.Now().UTC()); err != nil {
				c.log.Printf("collector: cleanup sessions: %v", err)
			}
			if err := c.store.CleanupLoginAttempts(ctx, time.Now().UTC().Add(-24*time.Hour)); err != nil {
				c.log.Printf("collector: cleanup login attempts: %v", err)
			}
		}
	}
}

// Status returns the current collector state.
func (c *Collector) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := Status{Running: c.running.Load(), LastError: c.lastErr}
	if !c.lastOK.IsZero() {
		t := c.lastOK
		s.LastSuccessAt = &t
	}
	if !c.lastErrAt.IsZero() {
		t := c.lastErrAt
		s.LastErrorAt = &t
	}
	return s
}

// RunOnce performs one collection cycle.
func (c *Collector) RunOnce(ctx context.Context) error {
	if !c.running.CompareAndSwap(false, true) {
		return nil
	}
	defer c.running.Store(false)

	if c.client == nil || c.client.BaseURL() == "" || c.client.Token() == "" {
		return nil
	}
	err := c.collect(ctx)
	c.mu.Lock()
	if err != nil {
		c.lastErrAt = time.Now().UTC()
		c.lastErr = err.Error()
		_ = c.store.SetSetting(ctx, "collector.last_error", err.Error(), "string", "collector")
	} else {
		c.lastOK = time.Now().UTC()
		c.lastErr = ""
		_ = c.store.SetSetting(ctx, "collector.last_success_at", c.lastOK.Format(time.RFC3339), "string", "collector")
		_ = c.store.SetSetting(ctx, "collector.last_error", "", "string", "collector")
		c.metrics.CollectorLastSuccess.Set(float64(c.lastOK.Unix()))
	}
	c.mu.Unlock()
	if err != nil {
		c.metrics.CollectorErrors.Inc()
	}
	return err
}

func (c *Collector) collect(ctx context.Context) error {
	summary, err := c.client.StatsSummary(ctx)
	if err != nil {
		c.metrics.TelemtUp.Set(0)
		return fmt.Errorf("статистика telemt: %w", err)
	}
	c.metrics.TelemtUp.Set(1)
	c.metrics.TelemtConnections.Set(float64(summary.ConnectionsTotal))
	c.metrics.TelemtUsers.Set(float64(summary.ConfiguredUsers))

	users, err := c.client.ListUsers(ctx)
	if err != nil {
		return fmt.Errorf("список пользователей telemt: %w", err)
	}

	quotas, quotaErr := c.client.UsersQuota(ctx)
	if quotaErr != nil {
		c.log.Printf("collector: quota: %v", quotaErr)
	}
	active, activeErr := c.client.ActiveIPs(ctx)
	if activeErr != nil {
		c.log.Printf("collector: active ips: %v", activeErr)
	}
	thresholds, _ := c.store.ListRiskThresholds(ctx)
	thresholdMap := make(map[string]float64, len(thresholds))
	for _, t := range thresholds {
		thresholdMap[t.ID] = t.Value
	}

	quotaByUser := make(map[string]telemtclient.UserQuota, len(quotas))
	for _, q := range quotas {
		quotaByUser[q.Username] = q
	}
	activeByUser := make(map[string][]string, len(active))
	for _, a := range active {
		activeByUser[a.Username] = a.ActiveIPs
	}

	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	var partial []string
	for _, u := range users {
		client, err := c.ensureClient(ctx, u)
		if err != nil {
			partial = append(partial, fmt.Sprintf("%s: %v", u.Username, err))
			continue
		}
		var delta int64
		if q, ok := quotaByUser[u.Username]; ok {
			cur := int64(q.UsedBytes)
			delta = cur - client.Quota.UsedBytes
			if delta < 0 {
				delta = cur
			}
			if delta > 0 {
				if err := c.store.AddTrafficDaily(ctx, day, client.ID, 0, delta, 0); err != nil {
					partial = append(partial, fmt.Sprintf("%s: трафик: %v", u.Username, err))
				}
				if err := c.store.AddTrafficTotals(ctx, client.ID, 0, delta); err != nil {
					partial = append(partial, fmt.Sprintf("%s: итоги: %v", u.Username, err))
				}
			}
			var periodStart *time.Time
			if q.LastResetEpoch > 0 {
				t := time.Unix(int64(q.LastResetEpoch), 0).UTC()
				periodStart = &t
			}
			if err := c.store.SetClientQuotaState(ctx, client.ID, cur, periodStart); err != nil {
				partial = append(partial, fmt.Sprintf("%s: квота: %v", u.Username, err))
			}
		}
		ips := activeByUser[u.Username]
		if len(ips) == 0 && len(u.ActiveUniqueIPList) > 0 {
			ips = u.ActiveUniqueIPList
		}
		for _, ip := range ips {
			info := c.geo.Lookup(ip)
			_ = c.store.UpsertIPGeo(ctx, ip, store.GeoInfo{
				CountryCode: info.CountryCode, CountryName: info.CountryName,
				ASN: info.ASN, Operator: info.Operator,
				Latitude: info.Latitude, Longitude: info.Longitude,
			})
			if err := c.store.UpsertIPHistory(ctx, store.IPRecord{
				ClientID: client.ID, IP: ip,
				CountryCode: info.CountryCode, CountryName: info.CountryName,
				ASN: info.ASN, Operator: info.Operator,
				Latitude: info.Latitude, Longitude: info.Longitude,
				LastSeen: now,
			}); err != nil {
				partial = append(partial, fmt.Sprintf("%s: IP %s: %v", u.Username, ip, err))
			}
		}
		c.evaluateRisk(ctx, client, u, delta, thresholdMap)
	}

	payload, _ := json.Marshal(map[string]any{
		"uptime_seconds":       summary.UptimeSeconds,
		"connections_total":    summary.ConnectionsTotal,
		"connections_bad":      summary.ConnectionsBadTotal,
		"configured_users":     summary.ConfiguredUsers,
		"collected_at":         now.Format(time.RFC3339),
		"quota_available":      quotaErr == nil,
		"active_ips_available": activeErr == nil,
	})
	_ = c.store.SetSetting(ctx, "collector.summary_json", string(payload), "json", "collector")

	if len(partial) > 0 {
		return errors.New(strings.Join(partial, "; "))
	}
	return nil
}

func (c *Collector) ensureClient(ctx context.Context, u telemtclient.User) (store.Client, error) {
	existing, err := c.store.GetClientByUsername(ctx, u.Username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Client{}, err
	}
	var expires *time.Time
	if u.ExpirationRFC3339 != nil {
		if t, e := time.Parse(time.RFC3339, *u.ExpirationRFC3339); e == nil {
			expires = &t
		}
	}
	adTag := ""
	if u.UserADTag != nil {
		adTag = *u.UserADTag
	}
	limits := store.ClientLimits{
		MaxTCPConns:      u.MaxTCPConns,
		MaxUniqueIPs:     u.MaxUniqueIPs,
		DataQuotaBytes:   u.DataQuotaBytes,
		RateLimitUpBPS:   u.RateLimitUpBPS,
		RateLimitDownBPS: u.RateLimitDownBPS,
	}
	if errors.Is(err, store.ErrNotFound) {
		return c.store.CreateClient(ctx, store.Client{
			Username: u.Username, Enabled: u.Enabled, ADTag: adTag,
			ExpiresAt: expires, Limits: limits,
		})
	}
	existing.Enabled = u.Enabled
	existing.ADTag = adTag
	existing.ExpiresAt = expires
	existing.Limits = limits
	return c.store.UpdateClient(ctx, existing)
}

func (c *Collector) evaluateRisk(ctx context.Context, client store.Client, u telemtclient.User, trafficDelta int64, thresholds map[string]float64) {
	check := func(reason, severity, details string, value, limit float64) {
		if limit <= 0 || value <= limit {
			return
		}
		key := client.ID + "|" + reason
		c.riskMu.Lock()
		last, seen := c.lastRisk[key]
		if seen && time.Since(last) < time.Hour {
			c.riskMu.Unlock()
			return
		}
		c.lastRisk[key] = time.Now()
		c.riskMu.Unlock()
		ev := store.RiskEvent{
			ClientID: client.ID, Severity: severity, Reason: reason, Details: details,
			IP: client.LastIP, CountryCode: client.CountryCode,
		}
		if err := c.store.AppendRiskEvent(ctx, ev); err != nil {
			c.log.Printf("collector: risk event: %v", err)
			return
		}
		if c.notify != nil {
			c.notify.Notify(ctx, "risk.detected", map[string]any{
				"client_id": client.ID, "username": client.Username,
				"severity": severity, "reason": reason, "details": details,
			})
		}
	}
	check("unique_ips_24h", "medium",
		fmt.Sprintf("Уникальных IP: %d (порог %.0f)", u.ActiveUniqueIPs, thresholds["unique_ips_24h"]),
		float64(u.ActiveUniqueIPs), thresholds["unique_ips_24h"])
	check("connections_1h", "medium",
		fmt.Sprintf("Активных соединений: %d (порог %.0f)", u.CurrentConnections, thresholds["connections_1h"]),
		float64(u.CurrentConnections), thresholds["connections_1h"])
	if trafficDelta > 0 {
		mb := float64(trafficDelta) / (1024 * 1024)
		check("traffic_24h_mb", "high",
			fmt.Sprintf("Трафик за интервал: %.1f МБ (порог %.0f МБ)", mb, thresholds["traffic_24h_mb"]),
			mb, thresholds["traffic_24h_mb"])
	}
	// Prune old dedup entries.
	c.riskMu.Lock()
	for k, ts := range c.lastRisk {
		if time.Since(ts) > 2*time.Hour {
			delete(c.lastRisk, k)
		}
	}
	c.riskMu.Unlock()
}
