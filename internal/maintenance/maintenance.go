// Package maintenance runs scheduled backups and quota resets.
package maintenance

import (
	"context"
	"log"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/backups"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

// Runner executes periodic maintenance tasks.
type Runner struct {
	store     *store.Store
	telemt    *telemtclient.Client
	log       *log.Logger
	backupDir string
}

// New creates a maintenance runner.
func New(st *store.Store, client *telemtclient.Client, logger *log.Logger, backupDir string) *Runner {
	if backupDir == "" {
		backupDir = "./data/backups"
	}
	return &Runner{store: st, telemt: client, log: logger, backupDir: backupDir}
}

// Start runs the maintenance loop until ctx is cancelled.
func (r *Runner) Start(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	select {
	case <-ctx.Done():
		return
	case <-time.After(30 * time.Second):
	}
	r.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

func (r *Runner) tick(ctx context.Context) {
	r.maybeBackup(ctx)
	r.maybeResetQuota(ctx)
	r.maybeRotateSponsors(ctx)
}

func (r *Runner) maybeRotateSponsors(ctx context.Context) {
	if _, err := r.RotateSponsors(ctx, false); err != nil {
		r.log.Printf("maintenance: sponsor rotation: %v", err)
	}
}

func (r *Runner) maybeBackup(ctx context.Context) {
	schedule, err := r.store.GetBackupSchedule(ctx)
	if err != nil || !schedule.Enabled {
		return
	}
	status, _ := r.store.GetBackupStatus(ctx)
	now := time.Now().UTC()
	if status.NextRunAt != nil && now.Before(*status.NextRunAt) {
		return
	}
	keep := schedule.Keep
	if keep <= 0 {
		keep = 7
	}
	interval := time.Duration(schedule.IntervalSecs) * time.Second
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	next := now.Add(interval)
	_ = r.store.SetBackupStatus(ctx, store.BackupStatus{
		LastStartedAt: &now, LastFinishedAt: status.LastFinishedAt, LastStatus: "running",
		LastPath: status.LastPath, NextRunAt: &next,
	})
	dest, err := backups.Create(ctx, r.store, r.backupDir, now)
	if err != nil {
		finished := time.Now().UTC()
		r.log.Printf("maintenance: backup: %v", err)
		_ = r.store.SetBackupStatus(ctx, store.BackupStatus{
			LastStartedAt: &now, LastFinishedAt: &finished, LastStatus: "error",
			LastPath: status.LastPath, LastError: err.Error(), NextRunAt: &next,
		})
		return
	}
	finished := time.Now().UTC()
	backups.Prune(r.backupDir, keep)
	_ = r.store.SetBackupStatus(ctx, store.BackupStatus{
		LastStartedAt: &now, LastFinishedAt: &finished, LastStatus: "ok",
		LastPath: dest, NextRunAt: &next,
	})
	r.log.Printf("maintenance: backup written to %s", dest)
}

func (r *Runner) maybeResetQuota(ctx context.Context) {
	schedule, err := r.store.GetQuotaResetSchedule(ctx)
	if err != nil || !schedule.Enabled {
		return
	}
	now := time.Now().UTC()
	lastRaw, _ := r.store.GetSetting(ctx, "quota.last_reset_at")
	if lastRaw != "" {
		if last, err := time.Parse(time.RFC3339, lastRaw); err == nil {
			interval := time.Duration(schedule.IntervalSecs) * time.Second
			if interval <= 0 {
				interval = 30 * 24 * time.Hour
			}
			if now.Sub(last) < interval {
				return
			}
		}
	}
	clients, _, err := r.store.ListClients(ctx, store.ClientFilter{Limit: 10000})
	if err != nil {
		r.log.Printf("maintenance: list clients: %v", err)
		return
	}
	for _, c := range clients {
		if c.Limits.DataQuotaBytes == nil {
			continue
		}
		if r.telemt != nil && r.telemt.BaseURL() != "" && r.telemt.Token() != "" {
			if err := r.telemt.ResetQuota(ctx, c.Username); err != nil {
				_ = r.store.AppendQuotaResetLog(ctx, c.ID, nil, &now, "error", err.Error())
				continue
			}
		}
		if err := r.store.SetClientQuotaState(ctx, c.ID, 0, &now); err != nil {
			_ = r.store.AppendQuotaResetLog(ctx, c.ID, nil, &now, "error", err.Error())
			continue
		}
		_ = r.store.AppendQuotaResetLog(ctx, c.ID, nil, &now, "ok", "")
	}
	_ = r.store.SetSetting(ctx, "quota.last_reset_at", now.Format(time.RFC3339), "string", "maintenance")
	r.log.Printf("maintenance: quota reset completed")
}
