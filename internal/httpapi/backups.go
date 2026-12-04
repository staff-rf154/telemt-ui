package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

func (s *Server) handleGetBackups(w http.ResponseWriter, r *http.Request) {
	schedule, err := s.store.GetBackupSchedule(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить расписание резервных копий")
		return
	}
	status, _ := s.store.GetBackupStatus(r.Context())
	quota, _ := s.store.GetQuotaResetSchedule(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"schedule": schedule, "status": status, "quota_reset": quota,
	})
}

func (s *Server) handleSetBackups(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled      bool  `json:"enabled"`
		IntervalSecs int64 `json:"interval_secs"`
		Keep         int   `json:"keep"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	fields := map[string]string{}
	if body.IntervalSecs < 60 {
		fields["interval_secs"] = "Минимум 60 секунд"
	}
	if body.Keep < 1 || body.Keep > 100 {
		fields["keep"] = "Хранить от 1 до 100 копий"
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте расписание", fields)
		return
	}
	if err := s.store.SetBackupSchedule(r.Context(), store.BackupSchedule{
		Enabled: body.Enabled, IntervalSecs: body.IntervalSecs, Keep: body.Keep,
	}); err != nil {
		s.storeError(w, err, "Не удалось сохранить расписание")
		return
	}
	s.audit(r, "backup.schedule", "backup", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request) {
	schedule, err := s.store.GetBackupSchedule(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить расписание")
		return
	}
	keep := schedule.Keep
	if keep <= 0 {
		keep = 7
	}
	dir := "./data/backups"
	if s.cfg != nil && s.cfg.BackupDir != "" {
		dir = s.cfg.BackupDir
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.storeError(w, err, "Не удалось создать каталог резервных копий")
		return
	}
	now := time.Now().UTC()
	name := "telemt-ui-" + now.Format("20060102-150405") + ".db"
	dest := filepath.Join(dir, name)
	interval := time.Duration(schedule.IntervalSecs) * time.Second
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	next := now.Add(interval)
	prev, _ := s.store.GetBackupStatus(r.Context())
	_ = s.store.SetBackupStatus(r.Context(), store.BackupStatus{
		LastStartedAt: &now, LastFinishedAt: prev.LastFinishedAt, LastStatus: "running",
		LastPath: prev.LastPath, NextRunAt: &next,
	})
	if err := s.store.Backup(r.Context(), dest); err != nil {
		_ = s.store.SetBackupStatus(r.Context(), store.BackupStatus{
			LastStartedAt: &now, LastFinishedAt: &now, LastStatus: "error",
			LastPath: dest, LastError: err.Error(), NextRunAt: &next,
		})
		writeErr(w, http.StatusInternalServerError, "backup_failed", "Резервная копия не создана: "+err.Error())
		return
	}
	finished := time.Now().UTC()
	pruneBackups(dir, keep)
	_ = s.store.SetBackupStatus(r.Context(), store.BackupStatus{
		LastStartedAt: &now, LastFinishedAt: &finished, LastStatus: "ok",
		LastPath: dest, NextRunAt: &next,
	})
	s.audit(r, "backup.run", dest, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dest, "finished_at": finished})
}

func pruneBackups(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if (strings.HasPrefix(n, "telemt-ui-") || strings.HasPrefix(n, "tgadmin-")) && strings.HasSuffix(n, ".db") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

func (s *Server) handleGetQuotaReset(w http.ResponseWriter, r *http.Request) {
	q, err := s.store.GetQuotaResetSchedule(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить расписание сброса квот")
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleSetQuotaReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled      bool  `json:"enabled"`
		IntervalSecs int64 `json:"interval_secs"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.IntervalSecs < 60 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте интервал", map[string]string{"interval_secs": "Минимум 60 секунд"})
		return
	}
	if err := s.store.SetQuotaResetSchedule(r.Context(), store.QuotaResetSchedule{
		Enabled: body.Enabled, IntervalSecs: body.IntervalSecs,
	}); err != nil {
		s.storeError(w, err, "Не удалось сохранить расписание")
		return
	}
	s.audit(r, "quota.schedule", "quota", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunQuotaReset(w http.ResponseWriter, r *http.Request) {
	clients, _, err := s.store.ListClients(r.Context(), store.ClientFilter{Limit: 10000})
	if err != nil {
		s.storeError(w, err, "Не удалось получить клиентов")
		return
	}
	now := time.Now().UTC()
	results := make([]map[string]any, 0)
	for _, c := range clients {
		if c.Limits.DataQuotaBytes == nil {
			continue
		}
		if s.telemtConfigured() {
			if err := s.telemt.ResetQuota(r.Context(), c.Username); err != nil {
				_ = s.store.AppendQuotaResetLog(r.Context(), c.ID, nil, &now, "error", err.Error())
				results = append(results, map[string]any{"id": c.ID, "username": c.Username, "ok": false, "error": err.Error()})
				continue
			}
		}
		if err := s.store.SetClientQuotaState(r.Context(), c.ID, 0, &now); err != nil {
			_ = s.store.AppendQuotaResetLog(r.Context(), c.ID, nil, &now, "error", err.Error())
			results = append(results, map[string]any{"id": c.ID, "username": c.Username, "ok": false, "error": err.Error()})
			continue
		}
		_ = s.store.AppendQuotaResetLog(r.Context(), c.ID, nil, &now, "ok", "")
		results = append(results, map[string]any{"id": c.ID, "username": c.Username, "ok": true})
	}
	s.audit(r, "quota.reset", "quota", "")
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
