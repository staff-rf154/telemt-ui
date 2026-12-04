package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/staff-rf154/telemt-ui/internal/container"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
	"github.com/staff-rf154/telemt-ui/internal/telemtconfig"
)

type configParamDTO struct {
	Key             string   `json:"key"`
	LabelRU         string   `json:"label_ru"`
	DescriptionRU   string   `json:"description_ru"`
	GroupRU         string   `json:"group_ru"`
	Type            string   `json:"type"`
	Unit            string   `json:"unit,omitempty"`
	Value           any      `json:"value"`
	Default         any      `json:"default"`
	Min             *float64 `json:"min,omitempty"`
	Max             *float64 `json:"max,omitempty"`
	Step            *float64 `json:"step,omitempty"`
	Enum            []string `json:"enum,omitempty"`
	Advanced        bool     `json:"advanced"`
	RequiresRestart bool     `json:"requires_restart"`
	Dangerous       bool     `json:"dangerous"`
	Deprecated      bool     `json:"deprecated"`
	Editable        bool     `json:"editable"`
	Dynamic         bool     `json:"dynamic"`
	DependsOn       []string `json:"depends_on,omitempty"`
	Sensitivity     string   `json:"sensitivity"`
	Source          string   `json:"source"`
}

type configGroupDTO struct {
	ID     string           `json:"id"`
	Label  string           `json:"label"`
	Params []configParamDTO `json:"params"`
}

type configResponse struct {
	Revision string           `json:"revision,omitempty"`
	Source   string           `json:"source"`
	Groups   []configGroupDTO `json:"groups"`
	Warnings []string         `json:"warnings,omitempty"`
}

func (s *Server) schemaRows(ctx context.Context) ([]store.SchemaParam, error) {
	rows, err := s.store.ListSchema(ctx)
	if err == nil && len(rows) > 0 {
		return rows, nil
	}
	return telemtconfig.StoreParams(), nil
}

func (s *Server) schemaMap(ctx context.Context) (map[string]store.SchemaParam, []store.SchemaParam) {
	rows, _ := s.schemaRows(ctx)
	m := make(map[string]store.SchemaParam, len(rows))
	for _, p := range rows {
		m[p.Key] = p
	}
	return m, rows
}

// expandedMapKeys returns map-typed params that are fully represented by
// concrete child params. Rendering such a container would duplicate every
// child as one JSON blob, so the flat config table hides it and shows the
// children as separate "parameter | value" rows. Dynamic maps whose only
// children are placeholders ({username}, {hostname}) stay editable as JSON.
func expandedMapKeys(rows []store.SchemaParam) map[string]bool {
	isDynamic := func(key string) bool {
		return strings.ContainsAny(key, "{}") || strings.Contains(key, "[]")
	}
	hidden := make(map[string]bool)
	for _, p := range rows {
		if p.Type != "map" || isDynamic(p.Key) {
			continue
		}
		prefix := p.Key + "."
		for _, child := range rows {
			if strings.HasPrefix(child.Key, prefix) && !isDynamic(child.Key) {
				hidden[p.Key] = true
				break
			}
		}
	}
	return hidden
}

func (s *Server) handleGetConfigSchema(w http.ResponseWriter, r *http.Request) {
	_, rows := s.schemaMap(r.Context())
	out := make([]configParamDTO, 0, len(rows))
	for _, p := range rows {
		out = append(out, s.paramDTO(p, nil, "template"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"params": out})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	schema, rows := s.schemaMap(r.Context())
	if len(rows) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "schema_empty", "Схема конфигурации не загружена")
		return
	}
	hidden := expandedMapKeys(rows)
	if !s.telemtConfigured() {
		writeErr(w, http.StatusServiceUnavailable, "telemt_unavailable", "Control API не настроен")
		return
	}
	apiVals, apiRev, err := s.readAPIConfigValues(r.Context(), schema)
	if err != nil {
		s.telemtError(w, err)
		return
	}
	var warnings []string
	if err := s.persistConfigSnapshot(r.Context(), userFrom(r.Context()).Username, apiVals, schema); err != nil {
		warnings = append(warnings, "Не удалось сохранить копию конфигурации: "+err.Error())
	}
	groups := make([]configGroupDTO, 0)
	groupIndex := make(map[string]int)
	for _, p := range rows {
		if hidden[p.Key] {
			continue
		}
		val, source := apiVals[p.Key], "api"
		if _, ok := apiVals[p.Key]; !ok {
			val, source = decodeJSONValue(p.DefaultJSON), "default"
		}
		dto := s.paramDTO(p, val, source)
		label := p.GroupRU
		if label == "" {
			label = groupLabel(p.Key)
		}
		idx, ok := groupIndex[label]
		if !ok {
			idx = len(groups)
			groupIndex[label] = idx
			groups = append(groups, configGroupDTO{ID: label, Label: label})
		}
		groups[idx].Params = append(groups[idx].Params, dto)
	}
	writeJSON(w, http.StatusOK, configResponse{
		Revision: apiRev, Source: "api", Groups: groups, Warnings: warnings,
	})
}

func (s *Server) paramDTO(p store.SchemaParam, value any, source string) configParamDTO {
	dynamic := strings.ContainsAny(p.Key, "{}") || strings.Contains(p.Key, "[]")
	defaultVal := decodeJSONValue(p.DefaultJSON)
	var enum []string
	if p.EnumJSON != "" {
		_ = json.Unmarshal([]byte(p.EnumJSON), &enum)
	}
	var deps []string
	if p.DependsOnJSON != "" {
		_ = json.Unmarshal([]byte(p.DependsOnJSON), &deps)
	}
	label := p.LabelRU
	if label == "" {
		label = p.Key
	}
	dto := configParamDTO{
		Key: p.Key, LabelRU: label, DescriptionRU: p.DescriptionRU, GroupRU: p.GroupRU,
		Type: p.Type, Value: redactValue(p, value), Default: redactValue(p, defaultVal),
		Min: p.Min, Max: p.Max, Step: p.Step, Enum: enum,
		Advanced: p.Advanced, RequiresRestart: p.RequiresRestart, Dangerous: p.Dangerous,
		Deprecated: p.Deprecated, Dynamic: dynamic,
		Editable:  p.Editable && !dynamic && p.Key != "include",
		DependsOn: deps, Sensitivity: p.Sensitivity, Source: source,
	}
	if dynamic {
		dto.Value = nil
		dto.Source = "template"
		dto.Editable = false
	}
	if p.Type == "duration" {
		dto.Unit = "duration"
	}
	return dto
}

func decodeJSONValue(raw string) any {
	if raw == "" || raw == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return raw
	}
	return v
}

func redactValue(p store.SchemaParam, v any) any {
	if v == nil {
		return nil
	}
	lk := strings.ToLower(p.Key)
	redact := (p.Sensitivity != "" && p.Sensitivity != "public") ||
		p.Key == "access.users" ||
		strings.Contains(lk, "password") || strings.Contains(lk, "secret") ||
		strings.Contains(lk, "token") || strings.HasSuffix(lk, ".auth_header")
	if !redact {
		return v
	}
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k := range t {
			out[k] = "***"
		}
		return out
	case []any:
		return []any{"***"}
	default:
		return "***"
	}
}

func groupLabel(key string) string {
	top := key
	if i := strings.IndexByte(key, '.'); i >= 0 {
		top = key[:i]
	}
	switch top {
	case "general":
		return "Общие"
	case "network":
		return "Сеть"
	case "access":
		return "Доступ и пользователи"
	case "server":
		return "Сервер"
	case "upstreams":
		return "Апстримы"
	case "timeouts":
		return "Таймауты"
	case "censorship":
		return "Обход блокировок"
	case "logging":
		return "Логирование"
	case "web":
		return "Web"
	case "include":
		return "Include"
	case "default_dc":
		return "DC"
	case "dc_overrides":
		return "DC overrides"
	default:
		return "Прочее"
	}
}

func flattenValue(prefix string, v any, schema map[string]store.SchemaParam, out map[string]any) {
	if prefix != "" {
		if p, ok := schema[prefix]; ok && p.Type == "array" {
			out[prefix] = v
			return
		}
		if p, ok := schema[prefix]; ok && p.Type == "map" {
			out[prefix] = v
		}
	}
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flattenValue(key, child, schema, out)
		}
	default:
		if prefix != "" {
			out[prefix] = v
		}
	}
}

func (s *Server) readAPIConfigValues(ctx context.Context, schema map[string]store.SchemaParam) (map[string]any, string, error) {
	if s.telemt == nil || s.telemt.BaseURL() == "" || s.telemt.Token() == "" {
		return nil, "", errors.New("Control API не настроен")
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	snap, err := s.telemt.GetConfig(cctx)
	if err != nil {
		return nil, "", err
	}
	out := make(map[string]any)
	flattenValue("", snap.Data, schema, out)
	return out, snap.Revision, nil
}

// persistConfigSnapshot stores a copy of the live telemt config. Values that
// contain secrets, tokens or passwords are excluded; telemt_config is never
// used as a source of truth for reads.
func (s *Server) persistConfigSnapshot(ctx context.Context, actor string, vals map[string]any, schema map[string]store.SchemaParam) error {
	values := make([]store.ConfigValue, 0, len(vals))
	for key, val := range vals {
		p, ok := schema[key]
		if !ok || isSensitiveConfigKey(p, key) {
			continue
		}
		safe, keep := sanitizeConfigValue(key, val)
		if !keep {
			continue
		}
		raw, err := json.Marshal(safe)
		if err != nil {
			return err
		}
		values = append(values, store.ConfigValue{
			Scope: "telemt", Key: key, ValueJSON: string(raw), Type: p.Type,
			Source: "api", UpdatedBy: actor,
		})
	}
	return s.store.ReplaceConfigValues(ctx, "telemt", values)
}

func isSensitiveConfigKey(p store.SchemaParam, key string) bool {
	lk := strings.ToLower(key)
	if strings.EqualFold(p.Sensitivity, "credential") {
		return true
	}
	if key == "access.users" || strings.HasPrefix(key, "access.users.") {
		return true
	}
	return strings.Contains(lk, "password") || strings.Contains(lk, "secret") ||
		strings.Contains(lk, "token") || strings.HasSuffix(lk, ".auth_header")
}

func sanitizeConfigValue(key string, v any) (any, bool) {
	if isSensitiveLeaf(key) {
		return nil, false
	}
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for childKey, child := range t {
			fullKey := childKey
			if key != "" {
				fullKey = key + "." + childKey
			}
			safe, keep := sanitizeConfigValue(fullKey, child)
			if !keep {
				out[childKey] = "***"
				continue
			}
			out[childKey] = safe
		}
		return out, true
	case []any:
		out := make([]any, 0, len(t))
		for _, child := range t {
			safe, keep := sanitizeConfigValue(key+"[]", child)
			if !keep {
				out = append(out, "***")
				continue
			}
			out = append(out, safe)
		}
		return out, true
	default:
		return v, true
	}
}

func isSensitiveLeaf(key string) bool {
	lk := strings.ToLower(key)
	return strings.Contains(lk, "password") || strings.Contains(lk, "secret") ||
		strings.Contains(lk, "token") || strings.HasSuffix(lk, ".auth_header") ||
		strings.HasSuffix(lk, ".users")
}

type configPatchBody struct {
	Changes            map[string]json.RawMessage `json:"changes"`
	Restart            bool                       `json:"restart"`
	RestartConfirmed   bool                       `json:"restart_confirmed"`
	DangerousConfirmed bool                       `json:"dangerous_confirmed"`
	Revision           string                     `json:"revision"`
}

type configApplyResult struct {
	Applied         bool     `json:"applied"`
	RestartRequired bool     `json:"restart_required"`
	Revision        string   `json:"revision,omitempty"`
	ChangedPaths    []string `json:"changed_paths,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
	HistoryID       int64    `json:"history_id,omitempty"`
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	if !s.telemtConfigured() {
		writeErr(w, http.StatusServiceUnavailable, "telemt_unavailable", "Control API не настроен")
		return
	}
	var body configPatchBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.Changes) == 0 {
		writeErr(w, http.StatusBadRequest, "empty", "Нет изменений")
		return
	}
	decoded, params, restartNeeded, fields, restartPaths, _ := s.validateChanges(r.Context(), body.Changes, true)
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте значения", fields)
		return
	}
	if restartNeeded && !body.RestartConfirmed {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "Некоторые параметры требуют перезапуска telemt", "code": "restart_required",
			"restart_required": true, "paths": restartPaths,
		})
		return
	}
	res, err := s.applyChanges(r.Context(), userFrom(r.Context()).Username, decoded, params, body.Restart, restartNeeded, body.DangerousConfirmed, body.Revision)
	if err != nil {
		s.configError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type validationError struct {
	status  int
	code    string
	message string
	fields  map[string]string
	extra   map[string]any
}

func (e *validationError) Error() string { return e.message }

func (s *Server) configError(w http.ResponseWriter, err error) {
	var ve *validationError
	if errors.As(err, &ve) {
		if len(ve.fields) > 0 {
			writeFieldErr(w, ve.status, ve.message, ve.fields)
			return
		}
		payload := map[string]any{"error": ve.message, "code": ve.code}
		for k, v := range ve.extra {
			payload[k] = v
		}
		writeJSON(w, ve.status, payload)
		return
	}
	var apiErr *telemtclient.APIError
	if errors.As(err, &apiErr) {
		s.telemtError(w, err)
		return
	}
	s.storeError(w, err, "Не удалось применить конфигурацию")
}

func (s *Server) validateChanges(ctx context.Context, raw map[string]json.RawMessage, strict bool) (map[string]any, map[string]store.SchemaParam, bool, map[string]string, []string, []string) {
	schema, _ := s.schemaMap(ctx)
	decoded := make(map[string]any, len(raw))
	params := make(map[string]store.SchemaParam, len(raw))
	fields := map[string]string{}
	var restartPaths []string
	var warnings []string
	restartNeeded := false
	for key, rawVal := range raw {
		p, ok := schema[key]
		if !ok {
			if strict {
				fields[key] = "Неизвестный параметр"
			} else {
				warnings = append(warnings, "Пропущен неизвестный параметр: "+key)
			}
			continue
		}
		dynamic := strings.ContainsAny(key, "{}") || strings.Contains(key, "[]")
		if dynamic || !p.Editable || key == "include" {
			if strict {
				fields[key] = "Этот параметр нельзя менять через UI"
			} else {
				warnings = append(warnings, "Пропущен нередактируемый параметр: "+key)
			}
			continue
		}
		var val any
		if err := json.Unmarshal(rawVal, &val); err != nil {
			fields[key] = "Некорректное значение"
			continue
		}
		if msg := validateParamValue(p, val); msg != "" {
			fields[key] = msg
			continue
		}
		decoded[key] = val
		params[key] = p
		if p.RequiresRestart {
			restartNeeded = true
			restartPaths = append(restartPaths, key)
		}
	}
	sort.Strings(restartPaths)
	return decoded, params, restartNeeded, fields, restartPaths, warnings
}

func validateParamValue(p store.SchemaParam, v any) string {
	switch p.Type {
	case "bool":
		if _, ok := v.(bool); !ok {
			return "Ожидается true/false"
		}
	case "int":
		f, ok := toFloat(v)
		if !ok || f != float64(int64(f)) {
			return "Ожидается целое число"
		}
		if p.Min != nil && f < *p.Min {
			return fmt.Sprintf("Минимум: %v", *p.Min)
		}
		if p.Max != nil && f > *p.Max {
			return fmt.Sprintf("Максимум: %v", *p.Max)
		}
	case "float":
		f, ok := toFloat(v)
		if !ok {
			return "Ожидается число"
		}
		if p.Min != nil && f < *p.Min {
			return fmt.Sprintf("Минимум: %v", *p.Min)
		}
		if p.Max != nil && f > *p.Max {
			return fmt.Sprintf("Максимум: %v", *p.Max)
		}
	case "enum":
		s, ok := v.(string)
		if !ok {
			return "Ожидается строка"
		}
		var enum []string
		_ = json.Unmarshal([]byte(p.EnumJSON), &enum)
		if len(enum) > 0 {
			found := false
			for _, e := range enum {
				if e == s {
					found = true
					break
				}
			}
			if !found {
				return "Допустимые значения: " + strings.Join(enum, ", ")
			}
		}
	case "string", "path", "duration":
		if _, ok := v.(string); !ok {
			return "Ожидается строка"
		}
	case "array":
		if _, ok := v.([]any); !ok {
			return "Ожидается JSON-массив"
		}
	case "map":
		if _, ok := v.(map[string]any); !ok {
			return "Ожидается JSON-объект"
		}
	}
	return ""
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func (s *Server) applyChanges(ctx context.Context, actor string, changes map[string]any, params map[string]store.SchemaParam, restart, restartNeeded, dangerousConfirmed bool, revision string) (configApplyResult, error) {
	if !s.telemtConfigured() {
		return configApplyResult{}, &validationError{
			status: http.StatusServiceUnavailable, code: "telemt_unavailable",
			message: "Control API не настроен",
		}
	}
	for key, p := range params {
		if p.Dangerous && !dangerousConfirmed {
			return configApplyResult{}, &validationError{
				status: http.StatusConflict, code: "dangerous_confirmed_required",
				message: "Есть опасные изменения. Подтвердите их отдельно.",
				extra:   map[string]any{"paths": []string{key}, "dangerous_required": true},
			}
		}
	}
	changesJSON, _ := json.Marshal(map[string]any{"changes": changes, "restart": restart})
	historyID, err := s.store.AppendConfigHistory(ctx, actor, string(changesJSON), false, restartNeeded)
	if err != nil {
		return configApplyResult{}, err
	}
	result := configApplyResult{HistoryID: historyID, ChangedPaths: sortedKeys(changes), RestartRequired: restartNeeded}
	patch := map[string]any{}
	for k, v := range changes {
		setNested(patch, k, v)
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	err = s.telemt.ValidateConfig(cctx, patch)
	cancel()
	if err != nil {
		_ = s.store.MarkConfigHistoryApplied(ctx, historyID, false)
		return configApplyResult{}, err
	}
	cctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	pr, err := s.telemt.PatchConfig(cctx, patch, true, revision)
	cancel()
	if err != nil {
		_ = s.store.MarkConfigHistoryApplied(ctx, historyID, false)
		return configApplyResult{}, err
	}
	result.Revision = pr.Revision
	if len(pr.ChangedPaths) > 0 {
		result.ChangedPaths = pr.ChangedPaths
	}
	if pr.ProcessRestartRequired {
		result.RestartRequired = true
	}
	if pr.ReloadID != 0 {
		wctx, wcancel := context.WithTimeout(ctx, 30*time.Second)
		if _, err := s.telemt.WaitReload(wctx, pr.ReloadID, 30*time.Second); err != nil {
			result.Warnings = append(result.Warnings, "Reload не завершился: "+err.Error())
		}
		wcancel()
	}
	if err := s.saveConfigCopy(ctx, actor); err != nil {
		result.Warnings = append(result.Warnings, "Не удалось сохранить копию конфигурации: "+err.Error())
	}
	_ = s.store.MarkConfigHistoryApplied(ctx, historyID, true)
	result.Applied = true
	if result.RestartRequired || restart {
		if s.container != nil && s.container.Enabled() {
			rctx, cancel := context.WithTimeout(ctx, s.restartTimeout())
			err := s.container.Restart(rctx)
			if err == nil {
				_, err = s.container.WaitRunning(rctx, s.restartTimeout())
			}
			cancel()
			if err != nil {
				result.Warnings = append(result.Warnings, "Не удалось перезапустить telemt: "+err.Error())
			}
		} else {
			result.Warnings = append(result.Warnings, "Перезапустите telemt вручную, чтобы применить изменения")
		}
	}
	s.auditActor(ctx, actor, "telemt.config.update", "telemt", string(changesJSON))
	if s.webhooks != nil {
		s.webhooks.Notify(ctx, "telemt.config.updated", map[string]any{"paths": result.ChangedPaths, "restart": result.RestartRequired})
	}
	return result, nil
}

func (s *Server) saveConfigCopy(ctx context.Context, actor string) error {
	schema, _ := s.schemaMap(ctx)
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	snap, err := s.telemt.GetConfig(cctx)
	if err != nil {
		return err
	}
	vals := make(map[string]any)
	flattenValue("", snap.Data, schema, vals)
	return s.persistConfigSnapshot(ctx, actor, vals, schema)
}

func setNested(root map[string]any, key string, value any) {
	parts := strings.Split(key, ".")
	cur := root
	for i, part := range parts {
		if i == len(parts)-1 {
			cur[part] = value
			return
		}
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Server) restartTimeout() time.Duration {
	if s.cfg != nil && s.cfg.TelemtRestartTimeout > 0 {
		return s.cfg.TelemtRestartTimeout
	}
	return 60 * time.Second
}

func (s *Server) handleConfigHistory(w http.ResponseWriter, r *http.Request) {
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	size := parseIntDefault(r.URL.Query().Get("page_size"), 50)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 50
	}
	rows, err := s.store.ListConfigHistory(r.Context(), size, (page-1)*size)
	if err != nil {
		s.storeError(w, err, "Не удалось получить историю")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": rows, "page": page, "page_size": size})
}

func (s *Server) handleConfigRollback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		HistoryID        int64 `json:"history_id"`
		RestartConfirmed bool  `json:"restart_confirmed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	entry, err := s.store.GetConfigHistory(r.Context(), body.HistoryID)
	if err != nil {
		s.storeError(w, err, "Запись истории не найдена")
		return
	}
	var stored struct {
		Changes map[string]json.RawMessage `json:"changes"`
		Restart bool                       `json:"restart"`
	}
	if err := json.Unmarshal([]byte(entry.ChangesJSON), &stored); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_history", "Запись истории повреждена")
		return
	}
	decoded, params, restartNeeded, fields, restartPaths, _ := s.validateChanges(r.Context(), stored.Changes, true)
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "История содержит несовместимые параметры", fields)
		return
	}
	if restartNeeded && !body.RestartConfirmed {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "Для отката нужен перезапуск telemt", "code": "restart_required",
			"restart_required": true, "paths": restartPaths,
		})
		return
	}
	res, err := s.applyChanges(r.Context(), userFrom(r.Context()).Username, decoded, params, stored.Restart, restartNeeded, true, "")
	if err != nil {
		s.configError(w, err)
		return
	}
	s.audit(r, "telemt.config.rollback", fmt.Sprintf("%d", body.HistoryID), "")
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleConfigExport(w http.ResponseWriter, r *http.Request) {
	if !s.telemtConfigured() {
		writeErr(w, http.StatusServiceUnavailable, "telemt_unavailable", "Control API не настроен")
		return
	}
	cctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	snap, err := s.telemt.GetConfig(cctx)
	if err != nil {
		s.telemtError(w, err)
		return
	}
	data, err := toml.Marshal(snap.Data)
	if err != nil {
		s.storeError(w, err, "Не удалось собрать TOML")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="telemt.toml"`)
	_, _ = w.Write(data)
}

func (s *Server) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TOML             string `json:"toml"`
		Apply            bool   `json:"apply"`
		RestartConfirmed bool   `json:"restart_confirmed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var root map[string]any
	if err := toml.Unmarshal([]byte(body.TOML), &root); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_toml", "Некорректный TOML: "+err.Error())
		return
	}
	schema, _ := s.schemaMap(r.Context())
	flat := map[string]any{}
	flattenValue("", root, schema, flat)
	raw := map[string]json.RawMessage{}
	for k, v := range flat {
		b, err := json.Marshal(v)
		if err != nil {
			continue
		}
		raw[k] = b
	}
	decoded, params, restartNeeded, fields, restartPaths, warnings := s.validateChanges(r.Context(), raw, false)
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте импорт", fields)
		return
	}
	if !body.Apply {
		writeJSON(w, http.StatusOK, map[string]any{
			"changes": decoded, "restart_required": restartNeeded,
			"paths": restartPaths, "warnings": warnings,
		})
		return
	}
	if restartNeeded && !body.RestartConfirmed {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "Импорт требует перезапуска telemt", "code": "restart_required",
			"restart_required": true, "paths": restartPaths, "warnings": warnings,
		})
		return
	}
	res, err := s.applyChanges(r.Context(), userFrom(r.Context()).Username, decoded, params, false, restartNeeded, true, "")
	if err != nil {
		s.configError(w, err)
		return
	}
	res.Warnings = append(res.Warnings, warnings...)
	s.audit(r, "telemt.config.import", "toml", fmt.Sprintf("%d", len(decoded)))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTelemtUsers(w http.ResponseWriter, r *http.Request) {
	if !s.telemtConfigured() {
		writeErr(w, http.StatusServiceUnavailable, "telemt_unavailable", "Control API не настроен")
		return
	}
	users, err := s.telemt.ListUsers(r.Context())
	if err != nil {
		s.telemtError(w, err)
		return
	}
	hide := userFrom(r.Context()).Role == "viewer" && !s.viewerShowIP(r)
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		item := map[string]any{
			"username": u.Username, "enabled": u.Enabled, "in_runtime": u.InRuntime,
			"max_tcp_conns": u.MaxTCPConns, "max_unique_ips": u.MaxUniqueIPs,
			"expiration_rfc3339": u.ExpirationRFC3339, "data_quota_bytes": u.DataQuotaBytes,
			"rate_limit_up_bps": u.RateLimitUpBPS, "rate_limit_down_bps": u.RateLimitDownBPS,
			"current_connections": u.CurrentConnections, "active_unique_ips": u.ActiveUniqueIPs,
			"total_octets": u.TotalOctets,
		}
		if !hide {
			item["active_ips"] = u.ActiveUniqueIPList
			item["recent_ips"] = u.RecentUniqueIPList
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleTelemtStatus(w http.ResponseWriter, r *http.Request) {
	status := s.telemtStatus(r.Context())
	out := map[string]any{"telemt": status}
	if s.telemt != nil && status.Connected {
		cctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		if info, err := s.telemt.SystemInfo(cctx); err == nil {
			out["system"] = info
		}
		cancel()
	}
	if s.container != nil && s.container.Enabled() {
		cctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		if st, err := s.container.State(cctx); err == nil {
			out["container"] = st
		} else {
			out["container_error"] = err.Error()
		}
		cancel()
	} else {
		out["container_error"] = container.ErrManualRestart.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTelemtRestart(w http.ResponseWriter, r *http.Request) {
	if s.container == nil || !s.container.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, "manual_restart", container.ErrManualRestart.Error())
		return
	}
	cctx, cancel := context.WithTimeout(r.Context(), s.restartTimeout())
	defer cancel()
	if err := s.container.Restart(cctx); err != nil {
		s.storeError(w, err, "Не удалось перезапустить telemt")
		return
	}
	st, err := s.container.WaitRunning(cctx, s.restartTimeout())
	if err != nil {
		writeErr(w, http.StatusBadGateway, "restart_failed", err.Error())
		return
	}
	s.audit(r, "telemt.restart", "telemt", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": st})
}
