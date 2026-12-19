package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

type sponsorDTO struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	ADTag     string           `json:"ad_tag"`
	Channel   string           `json:"channel"`
	Enabled   bool             `json:"enabled"`
	CreatedAt string           `json:"created_at"`
	UpdatedAt string           `json:"updated_at"`
	Apply     *sponsorApplyDTO `json:"apply,omitempty"`
}

type sponsorApplyDTO struct {
	Applied         int      `json:"applied"`
	Assignments     int      `json:"assignments"`
	GlobalApplied   bool     `json:"global_applied"`
	RestartRequired bool     `json:"restart_required"`
	Warnings        []string `json:"warnings,omitempty"`
	Errors          []string `json:"errors,omitempty"`
}

type sponsorSettingsDTO struct {
	Enabled        bool   `json:"enabled"`
	IntervalSecs   int64  `json:"interval_secs"`
	GlobalADTag    string `json:"global_ad_tag"`
	UseMiddleProxy bool   `json:"use_middle_proxy"`
	ApplyToTelemt  bool   `json:"apply_to_telemt"`
	LastRotatedAt  string `json:"last_rotated_at,omitempty"`
	UpdatedAt      string `json:"updated_at"`
	UpdatedBy      string `json:"updated_by"`
}

type sponsorAssignmentDTO struct {
	ClientID    string `json:"client_id"`
	Username    string `json:"username"`
	SponsorID   string `json:"sponsor_id"`
	SponsorName string `json:"sponsor_name"`
	ADTag       string `json:"ad_tag"`
	AssignedAt  string `json:"assigned_at"`
	UntilAt     string `json:"until_at,omitempty"`
}

type sponsorImpressionDTO struct {
	Day         string `json:"day"`
	SponsorID   string `json:"sponsor_id"`
	SponsorName string `json:"sponsor_name"`
	ClientID    string `json:"client_id"`
	Username    string `json:"username"`
	Impressions int64  `json:"impressions"`
	FirstSeen   string `json:"first_seen"`
	LastSeen    string `json:"last_seen"`
}

func toSponsorDTO(sp store.Sponsor) sponsorDTO {
	return sponsorDTO{
		ID: sp.ID, Name: sp.Name, ADTag: sp.ADTag, Channel: sp.Channel,
		Enabled: sp.Enabled, CreatedAt: sp.CreatedAt.Format(time.RFC3339),
		UpdatedAt: sp.UpdatedAt.Format(time.RFC3339),
	}
}

// applySponsorOnSave pushes a freshly added/enabled sponsor to every client and,
// when enabled, to the global telemt config. Failures are reported as warnings:
// the sponsor itself is already saved.
func (s *Server) applySponsorOnSave(r *http.Request, sp store.Sponsor) *sponsorApplyDTO {
	out := &sponsorApplyDTO{}
	cfg, err := s.store.GetSponsorSettings(r.Context())
	if err != nil {
		out.Warnings = append(out.Warnings, "не удалось прочитать настройки спонсоров: "+err.Error())
	} else if cfg.ApplyToTelemt {
		applied, restart, warning := s.applySponsorGlobals(r.Context(), sp.ADTag, cfg.UseMiddleProxy)
		out.GlobalApplied = applied
		out.RestartRequired = restart
		if warning != "" {
			out.Warnings = append(out.Warnings, warning)
		}
		if applied {
			cfg.GlobalADTag = sp.ADTag
			actor := userFrom(r.Context()).Username
			if err := s.store.SetSponsorSettings(r.Context(), cfg, actor); err != nil {
				out.Warnings = append(out.Warnings, "не удалось сохранить global_ad_tag: "+err.Error())
			}
		}
	}

	if s.maint == nil {
		out.Warnings = append(out.Warnings, "планировщик не запущен — назначения клиентам не созданы")
		return out
	}
	cctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := s.maint.ApplySponsor(cctx, sp)
	if err != nil {
		out.Warnings = append(out.Warnings, "не удалось применить ad_tag клиентам: "+err.Error())
		return out
	}
	out.Applied = res.Applied
	out.Assignments = res.Assignments
	out.Warnings = append(out.Warnings, res.Warnings...)
	out.Errors = append(out.Errors, res.Errors...)
	return out
}

func toSponsorSettingsDTO(cfg store.SponsorSettings) sponsorSettingsDTO {
	out := sponsorSettingsDTO{
		Enabled: cfg.Enabled, IntervalSecs: cfg.IntervalSecs, GlobalADTag: cfg.GlobalADTag,
		UseMiddleProxy: cfg.UseMiddleProxy, ApplyToTelemt: cfg.ApplyToTelemt,
		UpdatedAt: cfg.UpdatedAt.Format(time.RFC3339), UpdatedBy: cfg.UpdatedBy,
	}
	if cfg.LastRotatedAt != nil {
		out.LastRotatedAt = cfg.LastRotatedAt.Format(time.RFC3339)
	}
	return out
}

func sponsorInputError(w http.ResponseWriter, name, adTag string, interval int64) bool {
	fields := map[string]string{}
	if name = strings.TrimSpace(name); name == "" {
		fields["name"] = "Укажите название"
	} else if len(name) > 100 {
		fields["name"] = "Не длиннее 100 символов"
	}
	if adTag = strings.TrimSpace(adTag); adTag == "" {
		fields["ad_tag"] = "Укажите ad_tag"
	} else if !hex32Re.MatchString(adTag) {
		fields["ad_tag"] = "ad_tag должен быть 32 hex-символа"
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля", fields)
		return true
	}
	if interval != 0 && (interval < 60 || interval > 2592000) {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля",
			map[string]string{"interval_secs": "Интервал от 60 до 2592000 секунд"})
		return true
	}
	return false
}

func (s *Server) handleListSponsors(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSponsors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось прочитать спонсоров")
		return
	}
	out := make([]sponsorDTO, 0, len(list))
	for _, sp := range list {
		out = append(out, toSponsorDTO(sp))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sponsors": out})
}

func (s *Server) handleCreateSponsor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		ADTag   string `json:"ad_tag"`
		Channel string `json:"channel"`
		Enabled *bool  `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if sponsorInputError(w, req.Name, req.ADTag, 0) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	sp, err := s.store.CreateSponsor(r.Context(), store.Sponsor{
		Name: strings.TrimSpace(req.Name), ADTag: strings.ToLower(strings.TrimSpace(req.ADTag)),
		Channel: strings.TrimSpace(req.Channel), Enabled: enabled,
	})
	if errors.Is(err, store.ErrDuplicateSponsor) {
		writeFieldErr(w, http.StatusConflict, "ad_tag уже используется",
			map[string]string{"ad_tag": "Этот ad_tag уже добавлен"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось создать спонсора")
		return
	}
	s.audit(r, "sponsors.create", sp.ID, "ad_tag="+sp.ADTag)
	dto := toSponsorDTO(sp)
	if sp.Enabled {
		dto.Apply = s.applySponsorOnSave(r, sp)
	}
	writeJSON(w, http.StatusCreated, dto)
}

func (s *Server) handleUpdateSponsor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name    string `json:"name"`
		ADTag   string `json:"ad_tag"`
		Channel string `json:"channel"`
		Enabled bool   `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if sponsorInputError(w, req.Name, req.ADTag, 0) {
		return
	}
	prev, err := s.store.GetSponsor(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "Спонсор не найден")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось прочитать спонсора")
		return
	}
	sp, err := s.store.UpdateSponsor(r.Context(), store.Sponsor{
		ID: id, Name: strings.TrimSpace(req.Name), ADTag: strings.ToLower(strings.TrimSpace(req.ADTag)),
		Channel: strings.TrimSpace(req.Channel), Enabled: req.Enabled,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "Спонсор не найден")
		return
	}
	if errors.Is(err, store.ErrDuplicateSponsor) {
		writeFieldErr(w, http.StatusConflict, "ad_tag уже используется",
			map[string]string{"ad_tag": "Этот ad_tag уже добавлен"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось сохранить спонсора")
		return
	}
	s.audit(r, "sponsors.update", sp.ID, "ad_tag="+sp.ADTag)
	dto := toSponsorDTO(sp)
	if sp.Enabled && (prev.ADTag != sp.ADTag || !prev.Enabled) {
		dto.Apply = s.applySponsorOnSave(r, sp)
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) handleDeleteSponsor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteSponsor(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "Спонсор не найден")
			return
		}
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось удалить спонсора")
		return
	}
	s.audit(r, "sponsors.delete", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetSponsorSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetSponsorSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось прочитать настройки")
		return
	}
	writeJSON(w, http.StatusOK, toSponsorSettingsDTO(cfg))
}

func (s *Server) handleSetSponsorSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled        bool   `json:"enabled"`
		IntervalSecs   int64  `json:"interval_secs"`
		GlobalADTag    string `json:"global_ad_tag"`
		UseMiddleProxy bool   `json:"use_middle_proxy"`
		ApplyToTelemt  bool   `json:"apply_to_telemt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.IntervalSecs < 60 || req.IntervalSecs > 2592000 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля",
			map[string]string{"interval_secs": "Интервал от 60 до 2592000 секунд"})
		return
	}
	globalTag := strings.ToLower(strings.TrimSpace(req.GlobalADTag))
	if globalTag != "" && !hex32Re.MatchString(globalTag) {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля",
			map[string]string{"global_ad_tag": "ad_tag должен быть 32 hex-символа"})
		return
	}

	cfg := store.SponsorSettings{
		Enabled: req.Enabled, IntervalSecs: req.IntervalSecs, GlobalADTag: globalTag,
		UseMiddleProxy: req.UseMiddleProxy, ApplyToTelemt: req.ApplyToTelemt,
	}
	actor := userFrom(r.Context()).Username
	if err := s.store.SetSponsorSettings(r.Context(), cfg, actor); err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось сохранить настройки")
		return
	}
	saved, _ := s.store.GetSponsorSettings(r.Context())

	out := map[string]any{
		"settings":         toSponsorSettingsDTO(saved),
		"applied":          false,
		"restart_required": false,
	}
	var warnings []string
	if req.ApplyToTelemt {
		applied, restart, warning := s.applySponsorGlobals(r.Context(), req.GlobalADTag, req.UseMiddleProxy)
		out["applied"] = applied
		out["restart_required"] = restart
		if warning != "" {
			warnings = append(warnings, warning)
		}
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	s.audit(r, "sponsors.settings", "sponsor_settings",
		"enabled="+strconv.FormatBool(req.Enabled)+" interval="+strconv.FormatInt(req.IntervalSecs, 10))
	writeJSON(w, http.StatusOK, out)
}

// applySponsorGlobals patches [general] ad_tag and use_middle_proxy in telemt.
// A failure is reported as a warning: settings are still saved locally.
func (s *Server) applySponsorGlobals(ctx context.Context, adTag string, useMiddleProxy bool) (bool, bool, string) {
	if s.telemt == nil {
		return false, false, "Клиент telemt не инициализирован"
	}
	apiURL, token := s.storedTelemt(ctx)
	if apiURL == "" || token == "" {
		return false, false, "telemt не настроен — изменения сохранены только в telemt-ui"
	}
	general := map[string]any{"use_middle_proxy": useMiddleProxy}
	if adTag != "" {
		general["ad_tag"] = strings.ToLower(adTag)
	}
	patch := map[string]any{"general": general}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pr, err := s.telemt.PatchConfig(cctx, patch, true, "")
	if err != nil {
		return false, false, "telemt отклонил изменения: " + err.Error()
	}
	return true, pr.ProcessRestartRequired, ""
}

func (s *Server) handleRotateSponsors(w http.ResponseWriter, r *http.Request) {
	if s.maint == nil {
		writeErr(w, http.StatusServiceUnavailable, "maintenance_unavailable",
			"Планировщик не запущен")
		return
	}
	cctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := s.maint.RotateSponsors(cctx, true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "rotate_failed", "Не удалось выполнить ротацию")
		return
	}
	s.audit(r, "sponsors.rotate", "sponsor_assignments",
		"assignments="+strconv.Itoa(res.Assignments))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSponsorAssignments(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListActiveSponsorAssignments(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось прочитать назначения")
		return
	}
	out := make([]sponsorAssignmentDTO, 0, len(list))
	for _, a := range list {
		dto := sponsorAssignmentDTO{
			ClientID: a.ClientID, Username: a.Username, SponsorID: a.SponsorID,
			SponsorName: a.SponsorName, ADTag: a.ADTag,
			AssignedAt: a.AssignedAt.Format(time.RFC3339),
		}
		if a.UntilAt != nil {
			dto.UntilAt = a.UntilAt.Format(time.RFC3339)
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, map[string]any{"assignments": out})
}

func (s *Server) handleSponsorImpressions(w http.ResponseWriter, r *http.Request) {
	day := strings.TrimSpace(r.URL.Query().Get("day"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.store.ListSponsorImpressions(r.Context(), day, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось прочитать показы")
		return
	}
	out := make([]sponsorImpressionDTO, 0, len(list))
	for _, im := range list {
		out = append(out, sponsorImpressionDTO{
			Day: im.Day, SponsorID: im.SponsorID, SponsorName: im.SponsorName,
			ClientID: im.ClientID, Username: im.Username, Impressions: im.Impressions,
			FirstSeen: im.FirstSeen.Format(time.RFC3339), LastSeen: im.LastSeen.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"impressions": out})
}

func (s *Server) handleSponsorStats(w http.ResponseWriter, r *http.Request) {
	day := strings.TrimSpace(r.URL.Query().Get("day"))
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	stats, err := s.store.SponsorAggregate(r.Context(), day)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Не удалось посчитать статистику")
		return
	}
	per := make([]map[string]any, 0, len(stats.PerSponsor))
	for _, st := range stats.PerSponsor {
		per = append(per, map[string]any{
			"sponsor_id": st.SponsorID, "sponsor_name": st.SponsorName,
			"today": st.Today, "all_time": st.AllTime,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"day": day, "today": stats.Today, "all_time": stats.AllTime,
		"active_assignments": stats.ActiveAssignments,
		"enabled_sponsors":   stats.EnabledSponsors,
		"per_sponsor":        per,
	})
}
