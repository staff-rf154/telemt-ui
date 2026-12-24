package httpapi

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/links"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
var hex32Re = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

type clientLimitsDTO struct {
	MaxTCPConns      *int64 `json:"max_tcp_conns"`
	MaxUniqueIPs     *int64 `json:"max_unique_ips"`
	DataQuotaBytes   *int64 `json:"data_quota_bytes"`
	RateLimitUpBPS   *int64 `json:"rate_limit_up_bps"`
	RateLimitDownBPS *int64 `json:"rate_limit_down_bps"`
}

type clientDTO struct {
	ID           string          `json:"id"`
	Username     string          `json:"username"`
	Enabled      bool            `json:"enabled"`
	ADTag        string          `json:"ad_tag,omitempty"`
	ExpiresAt    *time.Time      `json:"expires_at,omitempty"`
	Note         string          `json:"note,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	SecretSet    bool            `json:"secret_set"`
	Limits       clientLimitsDTO `json:"limits"`
	Trusted      []string        `json:"trusted,omitempty"`
	Quota        quotaDTO        `json:"quota"`
	FirstSeenAt  *time.Time      `json:"first_seen_at,omitempty"`
	LastSeenAt   *time.Time      `json:"last_seen_at,omitempty"`
	LastIP       string          `json:"last_ip,omitempty"`
	CountryCode  string          `json:"country_code,omitempty"`
	CountryName  string          `json:"country_name,omitempty"`
	Operator     string          `json:"operator,omitempty"`
	UniqueIPs    int             `json:"unique_ips"`
	TrafficToday int64           `json:"traffic_today"`
	TrafficTotal int64           `json:"traffic_total"`

	CurrentConnections *int64   `json:"current_connections"`
	ActiveUniqueIPs    *int64   `json:"active_unique_ips"`
	ActiveIPs          []string `json:"active_ips,omitempty"`
}

type quotaDTO struct {
	PeriodStart *time.Time `json:"period_start,omitempty"`
	UsedBytes   int64      `json:"used_bytes"`
}

type activeClientStats struct {
	CurrentConnections int64
	ActiveUniqueIPs    int64
	ActiveIPs          []string
}

func activeStatsMap(users []telemtclient.User) map[string]activeClientStats {
	out := make(map[string]activeClientStats, len(users))
	for _, u := range users {
		out[u.Username] = activeClientStats{
			CurrentConnections: u.CurrentConnections,
			ActiveUniqueIPs:    u.ActiveUniqueIPs,
			ActiveIPs:          u.ActiveUniqueIPList,
		}
	}
	return out
}

func activeStatsForUser(username string, u telemtclient.User) map[string]activeClientStats {
	u.Username = username
	return activeStatsMap([]telemtclient.User{u})
}

func activeIPSet(stats map[string]activeClientStats, username string) map[string]struct{} {
	st, ok := stats[username]
	if !ok || len(st.ActiveIPs) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(st.ActiveIPs))
	for _, ip := range st.ActiveIPs {
		set[ip] = struct{}{}
	}
	return set
}

func (s *Server) activeStatsByUsername(ctx context.Context) map[string]activeClientStats {
	if !s.telemtConfigured() {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	users, err := s.telemt.ListUsers(cctx)
	if err != nil {
		if s.log != nil {
			s.log.Printf("httpapi: активные подключения клиентов: %v", err)
		}
		return nil
	}
	return activeStatsMap(users)
}

func liveSortValue(stats map[string]activeClientStats, username, key string) int64 {
	st, ok := stats[username]
	if !ok {
		return 0
	}
	if key == "current_connections" {
		return st.CurrentConnections
	}
	return st.ActiveUniqueIPs
}

func (s *Server) clientDTO(r *http.Request, c store.Client, stats map[string]activeClientStats) clientDTO {
	u := userFrom(r.Context())
	hide := u.Role == "viewer" && !s.viewerShowIP(r)
	out := clientDTO{
		ID: c.ID, Username: c.Username, Enabled: c.Enabled, ADTag: c.ADTag,
		ExpiresAt: c.ExpiresAt, Note: c.Note, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		SecretSet: len(c.SecretEnc) > 0,
		Limits: clientLimitsDTO{
			MaxTCPConns: c.Limits.MaxTCPConns, MaxUniqueIPs: c.Limits.MaxUniqueIPs,
			DataQuotaBytes: c.Limits.DataQuotaBytes, RateLimitUpBPS: c.Limits.RateLimitUpBPS,
			RateLimitDownBPS: c.Limits.RateLimitDownBPS,
		},
		Quota:       quotaDTO{PeriodStart: c.Quota.PeriodStart, UsedBytes: c.Quota.UsedBytes},
		FirstSeenAt: c.FirstSeenAt,
		LastSeenAt:  c.LastSeenAt,
		CountryCode: c.CountryCode, CountryName: c.CountryName, Operator: c.Operator,
		UniqueIPs:    c.UniqueIPs,
		TrafficToday: c.TrafficToday,
		TrafficTotal: c.TrafficTotal,
	}
	if st, ok := stats[c.Username]; ok {
		connections := st.CurrentConnections
		ips := st.ActiveUniqueIPs
		out.CurrentConnections = &connections
		out.ActiveUniqueIPs = &ips
		if !hide {
			out.ActiveIPs = st.ActiveIPs
		}
	}
	if !hide {
		out.LastIP = c.LastIP
		out.Trusted = c.Trusted
	}
	return out
}

func (s *Server) handleListClients(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ClientFilter{
		Search: strings.TrimSpace(q.Get("search")),
		Sort:   q.Get("sort"),
		Order:  q.Get("order"),
	}
	if v := q.Get("enabled"); v != "" {
		b := v == "true" || v == "1"
		f.Enabled = &b
	}
	page := parseIntDefault(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	size := parseIntDefault(q.Get("page_size"), 50)
	if size < 1 || size > 200 {
		size = 50
	}
	f.Limit, f.Offset = size, (page-1)*size
	stats := s.activeStatsByUsername(r.Context())
	liveSort := f.Sort == "active_unique_ips" || f.Sort == "current_connections"
	var (
		clients []store.Client
		total   int
		err     error
	)
	if liveSort {
		allFilter := f
		allFilter.Sort = "username"
		allFilter.All = true
		clients, total, err = s.store.ListClients(r.Context(), allFilter)
	} else {
		clients, total, err = s.store.ListClients(r.Context(), f)
	}
	if err != nil {
		s.storeError(w, err, "Не удалось получить клиентов")
		return
	}
	if liveSort {
		desc := strings.EqualFold(f.Order, "desc")
		sort.SliceStable(clients, func(i, j int) bool {
			vi := liveSortValue(stats, clients[i].Username, f.Sort)
			vj := liveSortValue(stats, clients[j].Username, f.Sort)
			if vi == vj {
				return clients[i].Username < clients[j].Username
			}
			if desc {
				return vi > vj
			}
			return vi < vj
		})
		start := f.Offset
		if start > len(clients) {
			start = len(clients)
		}
		end := start + f.Limit
		if end > len(clients) {
			end = len(clients)
		}
		clients = clients[start:end]
	}
	out := make([]clientDTO, 0, len(clients))
	for _, c := range clients {
		out = append(out, s.clientDTO(r, c, stats))
	}
	allTotal, enabledTotal, _ := s.store.CountClients(r.Context())
	totals, _ := s.store.ListTrafficTotals(r.Context())
	var trafficTotal int64
	for _, t := range totals {
		trafficTotal += t.BytesIn + t.BytesOut
	}
	trafficTodayTotal, _ := s.store.SumTrafficToday(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"clients": out, "total": total, "page": page, "page_size": size,
		"clients_total": allTotal, "clients_enabled": enabledTotal,
		"traffic_total": trafficTotal, "traffic_today_total": trafficTodayTotal,
	})
}

func (s *Server) handleGetClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	writeJSON(w, http.StatusOK, s.clientDTO(r, c, s.activeStatsByUsername(r.Context())))
}

type clientLimitsBody struct {
	MaxTCPConns      *int64 `json:"max_tcp_conns"`
	MaxUniqueIPs     *int64 `json:"max_unique_ips"`
	DataQuotaBytes   *int64 `json:"data_quota_bytes"`
	RateLimitUpBPS   *int64 `json:"rate_limit_up_bps"`
	RateLimitDownBPS *int64 `json:"rate_limit_down_bps"`
}

type clientBody struct {
	Username  *string           `json:"username"`
	Secret    *string           `json:"secret"`
	Enabled   *bool             `json:"enabled"`
	ADTag     *string           `json:"ad_tag"`
	ExpiresAt *string           `json:"expires_at"`
	Note      *string           `json:"note"`
	Limits    *clientLimitsBody `json:"limits"`
	Trusted   *[]string         `json:"trusted"`
}

func (b clientBody) limits() store.ClientLimits {
	if b.Limits == nil {
		return store.ClientLimits{}
	}
	return store.ClientLimits{
		MaxTCPConns: b.Limits.MaxTCPConns, MaxUniqueIPs: b.Limits.MaxUniqueIPs,
		DataQuotaBytes: b.Limits.DataQuotaBytes, RateLimitUpBPS: b.Limits.RateLimitUpBPS,
		RateLimitDownBPS: b.Limits.RateLimitDownBPS,
	}
}

func (s *Server) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	var body clientBody
	if !decodeJSON(w, r, &body) {
		return
	}
	fields := map[string]string{}
	username := ""
	if body.Username != nil {
		username = strings.TrimSpace(*body.Username)
	}
	if !usernameRe.MatchString(username) {
		fields["username"] = "Имя: 1–64 символа, только A-Z a-z 0-9 _ . -"
	}
	secret := ""
	if body.Secret != nil {
		secret = strings.TrimSpace(*body.Secret)
	}
	if secret == "" {
		var err error
		secret, err = auth.NewSecret()
		if err != nil {
			s.storeError(w, err, "Не удалось создать секрет")
			return
		}
	} else if !hex32Re.MatchString(secret) {
		fields["secret"] = "Секрет должен быть 32 hex-символа"
	}
	adTag := ""
	if body.ADTag != nil {
		adTag = strings.TrimSpace(*body.ADTag)
		if adTag != "" && !hex32Re.MatchString(adTag) {
			fields["ad_tag"] = "AD tag должен быть 32 hex-символа"
		}
	}
	expires, err := parseExpires(body.ExpiresAt)
	if err != nil {
		fields["expires_at"] = err.Error()
	}
	trusted, err := normalizeTrusted(body.Trusted)
	if err != nil {
		fields["trusted"] = err.Error()
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	note := ""
	if body.Note != nil {
		note = *body.Note
	}
	if err := validateLimits(body.Limits); err != nil {
		fields["limits"] = err.Error()
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля", fields)
		return
	}
	if _, err := s.store.GetClientByUsername(r.Context(), username); err == nil {
		writeErr(w, http.StatusConflict, "exists", "Клиент с таким именем уже существует")
		return
	}
	var live map[string]activeClientStats
	if s.telemtConfigured() {
		resp, err := s.telemt.CreateUser(r.Context(), telemtclient.CreateUserRequest{
			Username: username, Secret: secret, UserADTag: adTag,
			MaxTCPConns: body.limits().MaxTCPConns, MaxUniqueIPs: body.limits().MaxUniqueIPs,
			ExpirationRFC3339: formatExpires(expires), DataQuotaBytes: body.limits().DataQuotaBytes,
			RateLimitUpBPS: body.limits().RateLimitUpBPS, RateLimitDownBPS: body.limits().RateLimitDownBPS,
			Enabled: &enabled,
		})
		if err != nil {
			s.telemtError(w, err)
			return
		}
		live = activeStatsForUser(username, resp.User)
		if resp.Secret != "" {
			secret = resp.Secret
		}
	}
	enc, err := s.secrets.EncryptString(secret)
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать секрет")
		return
	}
	c, err := s.store.CreateClient(r.Context(), store.Client{
		Username: username, SecretEnc: enc, Enabled: enabled, ADTag: adTag,
		ExpiresAt: expires, Note: note, Limits: body.limits(), Trusted: trusted,
	})
	if err != nil {
		if s.telemtConfigured() {
			_ = s.telemt.DeleteUser(r.Context(), username)
		}
		if errors.Is(err, store.ErrUserExists) {
			writeErr(w, http.StatusConflict, "exists", "Клиент с таким именем уже существует")
			return
		}
		s.storeError(w, err, "Не удалось сохранить клиента")
		return
	}
	s.audit(r, "client.created", c.Username, "")
	if s.webhooks != nil {
		s.webhooks.Notify(r.Context(), "client.created", map[string]any{"id": c.ID, "username": c.Username})
	}
	writeJSON(w, http.StatusCreated, s.clientDTO(r, c, live))
}

func (s *Server) handleUpdateClient(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	existing, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	var body clientBody
	if !decodeJSON(w, r, &body) {
		return
	}
	fields := map[string]string{}
	username := existing.Username
	if body.Username != nil {
		username = strings.TrimSpace(*body.Username)
		if !usernameRe.MatchString(username) {
			fields["username"] = "Имя: 1–64 символа, только A-Z a-z 0-9 _ . -"
		}
	}
	enabled := existing.Enabled
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	adTag := existing.ADTag
	if body.ADTag != nil {
		adTag = strings.TrimSpace(*body.ADTag)
		if adTag != "" && !hex32Re.MatchString(adTag) {
			fields["ad_tag"] = "AD tag должен быть 32 hex-символа"
		}
	}
	expires := existing.ExpiresAt
	if body.ExpiresAt != nil {
		expires, err = parseExpires(body.ExpiresAt)
		if err != nil {
			fields["expires_at"] = err.Error()
		}
	}
	note := existing.Note
	if body.Note != nil {
		note = *body.Note
	}
	limits := existing.Limits
	if body.Limits != nil {
		if err := validateLimits(body.Limits); err != nil {
			fields["limits"] = err.Error()
		}
		limits = body.limits()
	}
	trusted := existing.Trusted
	if body.Trusted != nil {
		trusted, err = normalizeTrusted(body.Trusted)
		if err != nil {
			fields["trusted"] = err.Error()
		}
	}
	secret := ""
	rotate := false
	if body.Secret != nil {
		secret = strings.TrimSpace(*body.Secret)
		if secret != "" && !hex32Re.MatchString(secret) {
			fields["secret"] = "Секрет должен быть 32 hex-символа"
		}
		if secret != "" {
			rotate = true
		}
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля", fields)
		return
	}
	if username != existing.Username {
		if _, err := s.store.GetClientByUsername(r.Context(), username); err == nil {
			writeErr(w, http.StatusConflict, "exists", "Клиент с таким именем уже существует")
			return
		}
	}
	var live map[string]activeClientStats
	if s.telemtConfigured() {
		if username != existing.Username {
			oldSecret := ""
			if len(existing.SecretEnc) > 0 {
				oldSecret, _ = s.secrets.DecryptString(existing.SecretEnc)
			}
			if rotate {
				oldSecret = secret
			}
			resp, err := s.telemt.CreateUser(r.Context(), telemtclient.CreateUserRequest{
				Username: username, Secret: oldSecret, UserADTag: adTag,
				MaxTCPConns: limits.MaxTCPConns, MaxUniqueIPs: limits.MaxUniqueIPs,
				ExpirationRFC3339: formatExpires(expires), DataQuotaBytes: limits.DataQuotaBytes,
				RateLimitUpBPS: limits.RateLimitUpBPS, RateLimitDownBPS: limits.RateLimitDownBPS,
				Enabled: &enabled,
			})
			if err != nil {
				s.telemtError(w, err)
				return
			}
			live = activeStatsForUser(username, resp.User)
			if err := s.telemt.DeleteUser(r.Context(), existing.Username); err != nil {
				_ = s.telemt.DeleteUser(r.Context(), username)
				s.telemtError(w, err)
				return
			}
			rotate = false
		} else {
			if rotate {
				if _, err := s.telemt.RotateSecret(r.Context(), username, secret); err != nil {
					s.telemtError(w, err)
					return
				}
			}
			patch := buildUserPatch(body, enabled, adTag, expires, limits)
			if len(patch) > 0 {
				user, err := s.telemt.PatchUser(r.Context(), username, patch)
				if err != nil {
					s.telemtError(w, err)
					return
				}
				live = activeStatsForUser(username, user)
			}
		}
	}
	if rotate {
		enc, err := s.secrets.EncryptString(secret)
		if err != nil {
			s.storeError(w, err, "Не удалось зашифровать секрет")
			return
		}
		existing.SecretEnc = enc
	}
	existing.Username = username
	existing.Enabled = enabled
	existing.ADTag = adTag
	existing.ExpiresAt = expires
	existing.Note = note
	existing.Limits = limits
	existing.Trusted = trusted
	updated, err := s.store.UpdateClient(r.Context(), existing)
	if err != nil {
		s.storeError(w, err, "Не удалось обновить клиента")
		return
	}
	s.audit(r, "client.updated", updated.Username, "")
	if s.webhooks != nil {
		s.webhooks.Notify(r.Context(), "client.updated", map[string]any{"id": updated.ID, "username": updated.Username})
	}
	writeJSON(w, http.StatusOK, s.clientDTO(r, updated, live))
}

func buildUserPatch(body clientBody, enabled bool, adTag string, expires *time.Time, limits store.ClientLimits) map[string]any {
	patch := map[string]any{}
	if body.Enabled != nil {
		patch["enabled"] = enabled
	}
	if body.ADTag != nil {
		if adTag == "" {
			patch["user_ad_tag"] = nil
		} else {
			patch["user_ad_tag"] = adTag
		}
	}
	if body.ExpiresAt != nil {
		if expires == nil {
			patch["expiration_rfc3339"] = nil
		} else {
			patch["expiration_rfc3339"] = expires.UTC().Format(time.RFC3339)
		}
	}
	if body.Limits != nil {
		patch["max_tcp_conns"] = limits.MaxTCPConns
		patch["max_unique_ips"] = limits.MaxUniqueIPs
		patch["data_quota_bytes"] = limits.DataQuotaBytes
		patch["rate_limit_up_bps"] = limits.RateLimitUpBPS
		patch["rate_limit_down_bps"] = limits.RateLimitDownBPS
	}
	return patch
}

func (s *Server) handleDeleteClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	if s.telemtConfigured() {
		if err := s.telemt.DeleteUser(r.Context(), c.Username); err != nil {
			var apiErr *telemtclient.APIError
			if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
				s.telemtError(w, err)
				return
			}
		}
	}
	if err := s.store.DeleteClient(r.Context(), c.ID); err != nil {
		s.storeError(w, err, "Не удалось удалить клиента")
		return
	}
	s.audit(r, "client.deleted", c.Username, "")
	if s.webhooks != nil {
		s.webhooks.Notify(r.Context(), "client.deleted", map[string]any{"id": c.ID, "username": c.Username})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClientRotate(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	secret, err := auth.NewSecret()
	if err != nil {
		s.storeError(w, err, "Не удалось создать секрет")
		return
	}
	if s.telemtConfigured() {
		if rotated, err := s.telemt.RotateSecret(r.Context(), c.Username, secret); err != nil {
			s.telemtError(w, err)
			return
		} else if rotated != "" {
			secret = rotated
		}
	}
	enc, err := s.secrets.EncryptString(secret)
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать секрет")
		return
	}
	if err := s.store.SetClientSecret(r.Context(), c.ID, enc); err != nil {
		s.storeError(w, err, "Не удалось сохранить секрет")
		return
	}
	s.audit(r, "client.secret_rotated", c.Username, "")
	if s.webhooks != nil {
		s.webhooks.Notify(r.Context(), "client.secret_rotated", map[string]any{"id": c.ID, "username": c.Username})
	}
	link := s.clientLink(r.Context(), secret)
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "link": link})
}

func (s *Server) handleClientEnable(w http.ResponseWriter, r *http.Request) {
	s.setClientEnabled(w, r, true)
}
func (s *Server) handleClientDisable(w http.ResponseWriter, r *http.Request) {
	s.setClientEnabled(w, r, false)
}

func (s *Server) setClientEnabled(w http.ResponseWriter, r *http.Request, enabled bool) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	if s.telemtConfigured() {
		if enabled {
			err = s.telemt.EnableUser(r.Context(), c.Username)
		} else {
			err = s.telemt.DisableUser(r.Context(), c.Username)
		}
		if err != nil {
			s.telemtError(w, err)
			return
		}
	}
	c.Enabled = enabled
	updated, err := s.store.UpdateClient(r.Context(), c)
	if err != nil {
		s.storeError(w, err, "Не удалось обновить клиента")
		return
	}
	action := "client.disabled"
	if enabled {
		action = "client.enabled"
	}
	s.audit(r, action, c.Username, "")
	writeJSON(w, http.StatusOK, s.clientDTO(r, updated, s.activeStatsByUsername(r.Context())))
}

func (s *Server) handleClientResetQuota(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	if s.telemtConfigured() {
		if err := s.telemt.ResetQuota(r.Context(), c.Username); err != nil {
			s.telemtError(w, err)
			return
		}
	}
	now := time.Now().UTC()
	if err := s.store.SetClientQuotaState(r.Context(), c.ID, 0, &now); err != nil {
		s.storeError(w, err, "Не удалось сбросить квоту")
		return
	}
	s.audit(r, "client.quota_reset", c.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClientLink(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	if len(c.SecretEnc) == 0 {
		writeErr(w, http.StatusConflict, "no_secret", "Секрет клиента неизвестен; выполните ротацию")
		return
	}
	secret, err := s.secrets.DecryptString(c.SecretEnc)
	if err != nil {
		s.storeError(w, err, "Не удалось расшифровать секрет")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"link": s.clientLink(r.Context(), secret)})
}

func (s *Server) handleClientSecret(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	if len(c.SecretEnc) == 0 {
		writeErr(w, http.StatusConflict, "no_secret", "Секрет клиента неизвестен; выполните ротацию")
		return
	}
	secret, err := s.secrets.DecryptString(c.SecretEnc)
	if err != nil {
		s.storeError(w, err, "Не удалось расшифровать секрет")
		return
	}
	s.audit(r, "client.secret.view", c.Username, "")
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret})
}

func (s *Server) handleClientIPs(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	size := parseIntDefault(r.URL.Query().Get("page_size"), 50)
	ips, err := s.store.ListIPHistory(r.Context(), c.ID, size, (page-1)*size)
	if err != nil {
		s.storeError(w, err, "Не удалось получить IP")
		return
	}
	hide := userFrom(r.Context()).Role == "viewer" && !s.viewerShowIP(r)
	active := activeIPSet(s.activeStatsByUsername(r.Context()), c.Username)
	out := make([]map[string]any, 0, len(ips))
	markedActive := map[string]bool{}
	for _, ip := range ips {
		item := map[string]any{
			"id":           ip.ID,
			"country_code": ip.CountryCode, "country_name": ip.CountryName,
			"asn": ip.ASN, "operator": ip.Operator,
			"latitude": ip.Latitude, "longitude": ip.Longitude,
			"first_seen": ip.FirstSeen, "last_seen": ip.LastSeen,
		}
		if !hide {
			_, isActive := active[ip.IP]
			if isActive && !markedActive[ip.IP] {
				markedActive[ip.IP] = true
			} else {
				isActive = false
			}
			item["ip"] = ip.IP
			item["active"] = isActive
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ips": out, "page": page, "page_size": size})
}

func (s *Server) handleClientTraffic(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	days := parseIntDefault(r.URL.Query().Get("days"), 30)
	totals, err := s.store.GetTrafficTotals(r.Context(), c.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.storeError(w, err, "Не удалось получить трафик")
		return
	}
	daily, err := s.store.ListTrafficDailyForClient(r.Context(), c.ID, days)
	if err != nil {
		s.storeError(w, err, "Не удалось получить трафик")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totals": totals, "daily": daily})
}

func (s *Server) handleClientAudit(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetClient(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Клиент не найден")
		return
	}
	events, total, err := s.store.ListAudit(r.Context(), store.AuditFilter{Target: c.Username, Limit: 100})
	if err != nil {
		s.storeError(w, err, "Не удалось получить историю")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "total": total})
}

func (s *Server) handleBulkClients(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	var body struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "validation", "Выберите клиентов")
		return
	}
	if len(body.IDs) > 500 {
		writeErr(w, http.StatusBadRequest, "validation", "Не более 500 клиентов за раз")
		return
	}
	results := make([]map[string]any, 0, len(body.IDs))
	for _, id := range body.IDs {
		c, err := s.store.GetClient(r.Context(), id)
		if err != nil {
			results = append(results, map[string]any{"id": id, "ok": false, "error": "не найден"})
			continue
		}
		if err := s.bulkAction(r.Context(), c, body.Action); err != nil {
			results = append(results, map[string]any{"id": id, "username": c.Username, "ok": false, "error": err.Error()})
			continue
		}
		results = append(results, map[string]any{"id": id, "username": c.Username, "ok": true})
	}
	s.audit(r, "clients.bulk", body.Action, fmt.Sprintf("%d", len(body.IDs)))
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) bulkAction(ctx context.Context, c store.Client, action string) error {
	switch action {
	case "enable", "disable":
		enabled := action == "enable"
		if s.telemtConfigured() {
			if enabled {
				if err := s.telemt.EnableUser(ctx, c.Username); err != nil {
					return err
				}
			} else {
				if err := s.telemt.DisableUser(ctx, c.Username); err != nil {
					return err
				}
			}
		}
		c.Enabled = enabled
		_, err := s.store.UpdateClient(ctx, c)
		return err
	case "delete":
		if s.telemtConfigured() {
			_ = s.telemt.DeleteUser(ctx, c.Username)
		}
		return s.store.DeleteClient(ctx, c.ID)
	case "reset_quota":
		if s.telemtConfigured() {
			if err := s.telemt.ResetQuota(ctx, c.Username); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		return s.store.SetClientQuotaState(ctx, c.ID, 0, &now)
	case "rotate":
		secret, err := auth.NewSecret()
		if err != nil {
			return err
		}
		if s.telemtConfigured() {
			if rotated, err := s.telemt.RotateSecret(ctx, c.Username, secret); err != nil {
				return err
			} else if rotated != "" {
				secret = rotated
			}
		}
		enc, err := s.secrets.EncryptString(secret)
		if err != nil {
			return err
		}
		return s.store.SetClientSecret(ctx, c.ID, enc)
	default:
		return fmt.Errorf("неизвестное действие %q", action)
	}
}

func (s *Server) handleExportClients(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	clients, _, err := s.store.ListClients(r.Context(), store.ClientFilter{Limit: 10000})
	if err != nil {
		s.storeError(w, err, "Не удалось получить клиентов")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="clients.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"username", "secret", "link", "enabled", "expires_at", "note", "last_ip", "country", "operator", "unique_ips", "max_tcp_conns", "max_unique_ips", "data_quota_bytes", "rate_limit_up_bps", "rate_limit_down_bps"})
	for _, c := range clients {
		secret := ""
		if len(c.SecretEnc) > 0 {
			secret, _ = s.secrets.DecryptString(c.SecretEnc)
		}
		expires := ""
		if c.ExpiresAt != nil {
			expires = c.ExpiresAt.UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{
			c.Username, secret, s.clientLink(r.Context(), secret), strconv.FormatBool(c.Enabled),
			expires, c.Note, c.LastIP, c.CountryCode, c.Operator, strconv.Itoa(c.UniqueIPs),
			ptrInt(c.Limits.MaxTCPConns), ptrInt(c.Limits.MaxUniqueIPs), ptrInt(c.Limits.DataQuotaBytes),
			ptrInt(c.Limits.RateLimitUpBPS), ptrInt(c.Limits.RateLimitDownBPS),
		})
	}
	cw.Flush()
	s.audit(r, "clients.export", "csv", "")
}

func (s *Server) firstClient(ctx context.Context) (store.Client, error) {
	clients, _, err := s.store.ListClients(ctx, store.ClientFilter{Limit: 1})
	if err != nil {
		return store.Client{}, err
	}
	if len(clients) == 0 {
		return store.Client{}, store.ErrNotFound
	}
	return clients[0], nil
}

func (s *Server) effectiveLink(ctx context.Context) links.Settings {
	ui := links.Settings{}
	if v, err := s.store.GetLinkSettings(ctx); err == nil {
		ui = links.Settings{Host: v.Host, Port: v.Port}
	}
	env := links.Settings{}
	if s.cfg != nil && s.cfg.PublicHost != "" {
		env = links.Settings{Host: s.cfg.PublicHost, Port: s.cfg.PublicPort}
	}
	tl := s.telemtLinkSettings(ctx)
	out := links.Effective(ui.Host, ui.Port, env.Host, env.Port, tl.Host, tl.Port, links.DetectHost())
	if out.Port == 0 {
		out.Port = 443
	}
	return out
}

func (s *Server) clientLink(ctx context.Context, secret string) string {
	if secret == "" {
		return ""
	}
	e := s.effectiveLink(ctx)
	return links.Build(e.Host, e.Port, s.linkSecret(ctx, secret))
}

func parseExpires(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, errors.New("дата должна быть в формате RFC3339")
	}
	u := t.UTC()
	return &u, nil
}

func formatExpires(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func normalizeTrusted(raw *[]string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	if len(*raw) > 100 {
		return nil, errors.New("не более 100 адресов")
	}
	out := make([]string, 0, len(*raw))
	for _, item := range *raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked().String())
			continue
		}
		if a, err := netip.ParseAddr(item); err == nil {
			out = append(out, a.String())
			continue
		}
		return nil, fmt.Errorf("некорректный IP или CIDR: %s", item)
	}
	return out, nil
}

func validateLimits(l *clientLimitsBody) error {
	if l == nil {
		return nil
	}
	vals := map[string]*int64{
		"max_tcp_conns": l.MaxTCPConns, "max_unique_ips": l.MaxUniqueIPs,
		"data_quota_bytes": l.DataQuotaBytes, "rate_limit_up_bps": l.RateLimitUpBPS,
		"rate_limit_down_bps": l.RateLimitDownBPS,
	}
	for name, v := range vals {
		if v != nil && *v < 0 {
			return fmt.Errorf("%s не может быть отрицательным", name)
		}
	}
	return nil
}

func parseIntDefault(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func ptrInt(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}
