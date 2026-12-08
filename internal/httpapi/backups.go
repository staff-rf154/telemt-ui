package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/backups"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

type backupFile struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at"`
}

func (s *Server) backupDir() string {
	if s.cfg != nil && s.cfg.BackupDir != "" {
		return s.cfg.BackupDir
	}
	return "./data/backups"
}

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
		"files": listBackupFiles(s.backupDir()),
	})
}

func listBackupFiles(dir string) []backupFile {
	entries := backups.List(dir)
	out := make([]backupFile, 0, len(entries))
	for _, entry := range entries {
		out = append(out, backupFile{
			Name:       entry.Name,
			Size:       entry.Size,
			ModifiedAt: entry.Modified.UTC().Format(time.RFC3339),
		})
	}
	return out
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	path, ok := backups.Resolve(s.backupDir(), r.URL.Query().Get("name"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "Некорректное имя файла")
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		writeErr(w, http.StatusNotFound, "not_found", "Резервная копия не найдена")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(path)))
	http.ServeFile(w, r, path)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	name, ok := backups.Resolve(s.backupDir(), body.Name)
	if !ok {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте файл", map[string]string{"name": "Некорректное имя файла"})
		return
	}
	if _, err := os.Stat(name); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "Резервная копия не найдена")
		return
	}
	if err := s.restoreFromFile(r.Context(), name); err != nil {
		writeErr(w, http.StatusBadRequest, "restore_failed", "Не удалось восстановить: "+err.Error())
		return
	}
	s.audit(r, "backup.restore", name, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_required": true})
	s.scheduleRestart()
}

func (s *Server) handleUploadBackup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "Ожидается multipart-загрузка файла")
		return
	}
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.storeError(w, err, "Не удалось создать каталог резервных копий")
		return
	}

	dest := ""
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, "upload_failed", "Не удалось прочитать файл: "+err.Error())
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			continue
		}
		_, full, err := backups.NewPath(dir, sanitizeUploadName(part.FileName()))
		if err != nil {
			_ = part.Close()
			writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось создать каталог: "+err.Error())
			return
		}
		dest = full
		if err := saveUpload(part, dest); err != nil {
			_ = part.Close()
			_ = os.RemoveAll(filepath.Dir(dest))
			writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось сохранить файл: "+err.Error())
			return
		}
		_ = part.Close()
		break
	}
	if dest == "" {
		writeErr(w, http.StatusBadRequest, "file_required", "Выберите файл резервной копии")
		return
	}

	if _, err := store.InspectBackup(r.Context(), dest); err != nil {
		_ = os.RemoveAll(filepath.Dir(dest))
		writeErr(w, http.StatusBadRequest, "invalid_backup", "Файл не является корректной резервной копией: "+err.Error())
		return
	}
	if err := s.restoreFromFile(r.Context(), dest); err != nil {
		writeErr(w, http.StatusBadRequest, "restore_failed", "Не удалось восстановить: "+err.Error())
		return
	}
	s.audit(r, "backup.upload", dest, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_required": true, "path": dest})
	s.scheduleRestart()
}

func saveUpload(src io.Reader, dest string) error {
	tmp := dest + ".upload"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Server) restoreFromFile(ctx context.Context, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	version, err := store.InspectBackup(ctx, abs)
	if err != nil {
		return err
	}
	current, err := s.store.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	if version > current {
		return fmt.Errorf("файл создан более новой версией (схема %d, текущая %d)", version, current)
	}
	return store.RequestRestore(s.store.Path(), abs)
}

func sanitizeUploadName(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	clean := strings.Trim(strings.TrimSpace(b.String()), ".")
	if clean == "" {
		clean = "uploaded"
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".db") {
		clean += ".db"
	}
	return clean
}

func (s *Server) scheduleRestart() {
	if s.restart == nil {
		return
	}
	go func() {
		time.Sleep(700 * time.Millisecond)
		s.restart()
	}()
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
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.storeError(w, err, "Не удалось создать каталог резервных копий")
		return
	}
	now := time.Now().UTC()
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
	dest, err := backups.Create(r.Context(), s.store, dir, now)
	if err != nil {
		_ = s.store.SetBackupStatus(r.Context(), store.BackupStatus{
			LastStartedAt: &now, LastFinishedAt: &now, LastStatus: "error",
			LastPath: prev.LastPath, LastError: err.Error(), NextRunAt: &next,
		})
		writeErr(w, http.StatusInternalServerError, "backup_failed", "Резервная копия не создана: "+err.Error())
		return
	}
	finished := time.Now().UTC()
	backups.Prune(dir, keep)
	_ = s.store.SetBackupStatus(r.Context(), store.BackupStatus{
		LastStartedAt: &now, LastFinishedAt: &finished, LastStatus: "ok",
		LastPath: dest, NextRunAt: &next,
	})
	s.audit(r, "backup.run", dest, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dest, "finished_at": finished})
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
