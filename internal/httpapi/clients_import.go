package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

const (
	maxImportBytes = 16 << 20
	maxImportRows  = 5000
)

type importEntry struct {
	row      int
	username string
	body     clientBody
	err      error
}

type importRowResult struct {
	Row      int    `json:"row"`
	Username string `json:"username,omitempty"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
}

func (s *Server) handleImportClients(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	entries, err := readImportEntries(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if len(entries) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "Файл не содержит клиентов")
		return
	}
	if len(entries) > maxImportRows {
		writeErr(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("Не более %d клиентов за раз", maxImportRows))
		return
	}

	results := make([]importRowResult, 0, len(entries))
	created, updated, failed := 0, 0, 0
	for _, entry := range entries {
		res := importRowResult{Row: entry.row, Username: entry.username}
		if entry.err != nil {
			res.Status, res.Error = "failed", entry.err.Error()
		} else {
			status, applyErr := s.applyImportEntry(r.Context(), entry)
			if applyErr != nil {
				res.Status, res.Error = "failed", applyErr.Error()
			} else {
				res.Status = status
				if status == "created" {
					created++
				} else {
					updated++
				}
			}
		}
		if res.Status == "failed" {
			failed++
		}
		results = append(results, res)
	}

	s.audit(r, "clients.import", "import", fmt.Sprintf("created=%d updated=%d failed=%d", created, updated, failed))
	writeJSON(w, http.StatusOK, map[string]any{
		"total": len(entries), "created": created, "updated": updated,
		"failed": failed, "results": results,
	})
}

func readImportEntries(r *http.Request) ([]importEntry, error) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.HasPrefix(mediaType, "multipart/") {
		reader, err := r.MultipartReader()
		if err != nil {
			return nil, errors.New("ожидается multipart-загрузка файла")
		}
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("не удалось прочитать файл: %w", err)
			}
			if part.FormName() != "file" || part.FileName() == "" {
				_ = part.Close()
				continue
			}
			raw, err := io.ReadAll(part)
			name := part.FileName()
			_ = part.Close()
			if err != nil {
				return nil, fmt.Errorf("не удалось прочитать файл: %w", err)
			}
			return parseImportFile(name, raw)
		}
		return nil, errors.New("выберите файл для импорта")
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать файл: %w", err)
	}
	return parseImportFile("", raw)
}

func parseImportFile(name string, raw []byte) ([]importEntry, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("файл пуст")
	}
	lower := strings.ToLower(name)
	isJSON := strings.HasSuffix(lower, ".json") || trimmed[0] == '[' || trimmed[0] == '{'
	if isJSON {
		return parseImportJSON(trimmed)
	}
	return parseImportCSV(trimmed)
}

func parseImportJSON(raw []byte) ([]importEntry, error) {
	var items []json.RawMessage
	if bytes.HasPrefix(raw, []byte("[")) {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("не удалось разобрать JSON: %w", err)
		}
	} else {
		var wrapper struct {
			Clients *[]json.RawMessage `json:"clients"`
		}
		if err := json.Unmarshal(raw, &wrapper); err != nil {
			return nil, fmt.Errorf("не удалось разобрать JSON: %w", err)
		}
		if wrapper.Clients == nil {
			return nil, errors.New("ожидается массив клиентов или объект с полем clients")
		}
		items = *wrapper.Clients
	}
	out := make([]importEntry, 0, len(items))
	for i, item := range items {
		var body clientBody
		entry := importEntry{row: i + 1}
		if err := json.Unmarshal(item, &body); err != nil {
			entry.err = fmt.Errorf("некорректный клиент: %w", err)
		} else if body.Username != nil {
			entry.username = strings.TrimSpace(*body.Username)
		}
		entry.body = body
		out = append(out, entry)
	}
	return out, nil
}

func parseImportCSV(raw []byte) ([]importEntry, error) {
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать CSV: %w", err)
	}
	if len(records) == 0 {
		return nil, errors.New("CSV пуст")
	}
	idx := map[string]int{}
	for i, name := range records[0] {
		idx[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := idx["username"]; !ok {
		return nil, errors.New("в CSV нет колонки username")
	}

	out := make([]importEntry, 0, len(records)-1)
	for i, rec := range records[1:] {
		empty := true
		for _, value := range rec {
			if strings.TrimSpace(value) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		entry := importEntry{row: i + 2}
		get := func(name string) (string, bool) {
			j, ok := idx[name]
			if !ok || j >= len(rec) {
				return "", false
			}
			return strings.TrimSpace(rec[j]), true
		}
		body := clientBody{}
		if v, ok := get("username"); ok {
			body.Username = &v
			entry.username = v
		}
		if v, ok := get("secret"); ok {
			body.Secret = &v
		}
		if v, ok := get("ad_tag"); ok {
			body.ADTag = &v
		}
		if v, ok := get("expires_at"); ok {
			body.ExpiresAt = &v
		}
		if v, ok := get("note"); ok {
			body.Note = &v
		}
		if v, ok := get("enabled"); ok && v != "" {
			enabled, err := parseCSVBool(v)
			if err != nil {
				entry.err = fmt.Errorf("колонка enabled: %w", err)
			} else {
				body.Enabled = &enabled
			}
		}
		limits := clientLimitsBody{}
		limitSet := false
		for _, column := range []struct {
			name string
			dst  **int64
		}{
			{"max_tcp_conns", &limits.MaxTCPConns},
			{"max_unique_ips", &limits.MaxUniqueIPs},
			{"data_quota_bytes", &limits.DataQuotaBytes},
			{"rate_limit_up_bps", &limits.RateLimitUpBPS},
			{"rate_limit_down_bps", &limits.RateLimitDownBPS},
		} {
			v, ok := get(column.name)
			if !ok {
				continue
			}
			value, err := parseCSVInt(v)
			if err != nil {
				entry.err = fmt.Errorf("колонка %s: %w", column.name, err)
				continue
			}
			*column.dst = value
			limitSet = true
		}
		if limitSet {
			body.Limits = &limits
		}
		entry.body = body
		out = append(out, entry)
	}
	return out, nil
}

func parseCSVBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "y", "on", "да":
		return true, nil
	case "0", "false", "no", "n", "off", "нет":
		return false, nil
	default:
		return false, fmt.Errorf("некорректное значение %q", raw)
	}
}

func parseCSVInt(raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("некорректное число %q", raw)
	}
	if n < 0 {
		return nil, errors.New("не может быть отрицательным")
	}
	return &n, nil
}

func (s *Server) applyImportEntry(ctx context.Context, entry importEntry) (string, error) {
	username := strings.TrimSpace(entry.username)
	if !usernameRe.MatchString(username) {
		return "", errors.New("имя: 1–64 символа, только A-Z a-z 0-9 _ . -")
	}

	existing, err := s.store.GetClientByUsername(ctx, username)
	exists := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", err
	}

	enabled := true
	adTag := ""
	note := ""
	var expires *time.Time
	limits := store.ClientLimits{}
	var trusted []string
	if exists {
		enabled = existing.Enabled
		adTag = existing.ADTag
		note = existing.Note
		expires = existing.ExpiresAt
		limits = existing.Limits
		trusted = existing.Trusted
	}

	body := entry.body
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if body.ADTag != nil {
		adTag = strings.TrimSpace(*body.ADTag)
		if adTag != "" && !hex32Re.MatchString(adTag) {
			return "", errors.New("AD tag должен быть 32 hex-символа")
		}
	}
	if body.ExpiresAt != nil {
		parsed, err := parseExpires(body.ExpiresAt)
		if err != nil {
			return "", fmt.Errorf("expires_at: %w", err)
		}
		expires = parsed
	}
	if body.Note != nil {
		note = *body.Note
	}
	if body.Limits != nil {
		if err := validateLimits(body.Limits); err != nil {
			return "", err
		}
		limits = body.limits()
	}
	if body.Trusted != nil {
		normalized, err := normalizeTrusted(body.Trusted)
		if err != nil {
			return "", err
		}
		trusted = normalized
	}

	secret := ""
	secretSet := false
	if body.Secret != nil {
		secret = strings.TrimSpace(*body.Secret)
		if secret != "" {
			if !hex32Re.MatchString(secret) {
				return "", errors.New("секрет должен быть 32 hex-символа")
			}
			secretSet = true
		}
	}

	if s.telemtConfigured() {
		synced, syncedSet, err := s.syncTelemtImport(ctx, username, exists, existing, secret, secretSet, enabled, adTag, expires, limits)
		if err != nil {
			return "", err
		}
		secret, secretSet = synced, syncedSet
	}

	if exists {
		existing.Enabled = enabled
		existing.ADTag = adTag
		existing.ExpiresAt = expires
		existing.Note = note
		existing.Limits = limits
		existing.Trusted = trusted
		if secretSet {
			enc, err := s.secrets.EncryptString(secret)
			if err != nil {
				return "", fmt.Errorf("не удалось зашифровать секрет: %w", err)
			}
			existing.SecretEnc = enc
		}
		if _, err := s.store.UpdateClient(ctx, existing); err != nil {
			return "", err
		}
		return "updated", nil
	}

	if secret == "" {
		secret, err = auth.NewSecret()
		if err != nil {
			return "", err
		}
	}
	enc, err := s.secrets.EncryptString(secret)
	if err != nil {
		return "", fmt.Errorf("не удалось зашифровать секрет: %w", err)
	}
	if _, err := s.store.CreateClient(ctx, store.Client{
		Username: username, SecretEnc: enc, Enabled: enabled, ADTag: adTag,
		ExpiresAt: expires, Note: note, Limits: limits, Trusted: trusted,
	}); err != nil {
		if errors.Is(err, store.ErrUserExists) {
			return "", errors.New("клиент с таким именем уже существует")
		}
		return "", err
	}
	return "created", nil
}

func (s *Server) syncTelemtImport(ctx context.Context, username string, exists bool, existing store.Client, secret string, secretSet bool, enabled bool, adTag string, expires *time.Time, limits store.ClientLimits) (string, bool, error) {
	if exists {
		patch := map[string]any{
			"enabled":             enabled,
			"max_tcp_conns":       limits.MaxTCPConns,
			"max_unique_ips":      limits.MaxUniqueIPs,
			"data_quota_bytes":    limits.DataQuotaBytes,
			"rate_limit_up_bps":   limits.RateLimitUpBPS,
			"rate_limit_down_bps": limits.RateLimitDownBPS,
		}
		if adTag == "" {
			patch["user_ad_tag"] = nil
		} else {
			patch["user_ad_tag"] = adTag
		}
		if expires == nil {
			patch["expiration_rfc3339"] = nil
		} else {
			patch["expiration_rfc3339"] = expires.UTC().Format(time.RFC3339)
		}
		needsCreate := false
		if _, err := s.telemt.PatchUser(ctx, username, patch); err != nil {
			if !isTelemtNotFound(err) {
				return "", false, err
			}
			needsCreate = true
		}
		if !needsCreate {
			if secretSet {
				rotated, err := s.telemt.RotateSecret(ctx, username, secret)
				if err != nil {
					if !isTelemtNotFound(err) {
						return "", false, err
					}
					needsCreate = true
				} else if rotated != "" {
					secret, secretSet = rotated, true
				}
			}
			if !needsCreate {
				return secret, secretSet, nil
			}
		}
		if secret == "" && len(existing.SecretEnc) > 0 {
			if decrypted, err := s.secrets.DecryptString(existing.SecretEnc); err == nil {
				secret = decrypted
			}
		}
	}

	if secret == "" {
		generated, err := auth.NewSecret()
		if err != nil {
			return "", false, err
		}
		secret, secretSet = generated, true
	}
	resp, err := s.telemt.CreateUser(ctx, telemtclient.CreateUserRequest{
		Username: username, Secret: secret, UserADTag: adTag,
		MaxTCPConns: limits.MaxTCPConns, MaxUniqueIPs: limits.MaxUniqueIPs,
		ExpirationRFC3339: formatExpires(expires), DataQuotaBytes: limits.DataQuotaBytes,
		RateLimitUpBPS: limits.RateLimitUpBPS, RateLimitDownBPS: limits.RateLimitDownBPS,
		Enabled: &enabled,
	})
	if err != nil {
		return "", false, err
	}
	if resp.Secret != "" {
		secret, secretSet = resp.Secret, true
	}
	return secret, secretSet, nil
}

func isTelemtNotFound(err error) bool {
	var apiErr *telemtclient.APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}
