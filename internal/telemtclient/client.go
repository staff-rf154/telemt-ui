// Package telemtclient is a typed client for the telemt Control API (v1).
package telemtclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// APIError is a non-2xx Control API response.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("Control API: HTTP %d", e.Status)
	}
	return e.Message
}

// IsAuth reports an authentication/authorization failure.
func (e *APIError) IsAuth() bool {
	return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
}

// Client talks to telemt over HTTP.
type Client struct {
	mu    sync.RWMutex
	base  string
	token string
	hc    *http.Client
}

// New creates a client. baseURL may be empty; callers must configure it.
func New(baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		token: token,
		hc:    &http.Client{Timeout: timeout},
	}
}

// Configure replaces the base URL and token.
func (c *Client) Configure(baseURL, token string) {
	c.mu.Lock()
	c.base = strings.TrimRight(baseURL, "/")
	c.token = token
	c.mu.Unlock()
}

// BaseURL returns the configured base URL.
func (c *Client) BaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.base
}

// Token returns the configured token.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *Client) credentials() (string, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.base, c.token
}

type envelope struct {
	OK       bool            `json:"ok"`
	Revision string          `json:"revision"`
	Data     json.RawMessage `json:"data"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) (string, error) {
	return c.doHeaders(ctx, method, path, in, out, nil)
}

func (c *Client) doHeaders(ctx context.Context, method, path string, in, out any, headers map[string]string) (string, error) {
	base, token := c.credentials()
	if base == "" {
		return "", errors.New("адрес Control API не задан")
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return "", err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return "", err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось подключиться к Control API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	var env envelope
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &env)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(http.StatusText(resp.StatusCode))
		code := ""
		if env.Error != nil {
			if env.Error.Message != "" {
				msg = env.Error.Message
			}
			code = env.Error.Code
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			msg = "Control API отклонил токен: проверьте TELEMT_API_TOKEN и whitelist в [server.api]"
		case http.StatusConflict:
			msg = "Конфигурация telemt изменилась; обновите данные и повторите"
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			msg = "Control API отклонил параметры: " + msg
		}
		return "", &APIError{Status: resp.StatusCode, Code: code, Message: msg}
	}
	if out == nil {
		return env.Revision, nil
	}
	if env.Data == nil {
		return env.Revision, errors.New("Control API вернул пустой ответ")
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return env.Revision, fmt.Errorf("не удалось разобрать ответ Control API: %w", err)
	}
	return env.Revision, nil
}

// Operation is one Control API operation.
type Operation struct {
	ID        string `json:"id"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	Available bool   `json:"available"`
}

// Capabilities describes the running telemt.
type Capabilities struct {
	APIVersion      string      `json:"api_version"`
	SchemaVersion   int         `json:"schema_version"`
	SoftwareVersion string      `json:"software_version"`
	ConfigSchema    string      `json:"config_schema"`
	ReadOnly        bool        `json:"read_only"`
	Operations      []Operation `json:"operations"`
}

// Capabilities fetches /v1/capabilities.
func (c *Client) Capabilities(ctx context.Context) (Capabilities, error) {
	var out Capabilities
	_, err := c.do(ctx, http.MethodGet, "/v1/capabilities", nil, &out)
	return out, err
}

// Health checks /v1/health.
func (c *Client) Health(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodGet, "/v1/health", nil, nil)
	return err
}

// SystemInfo is /v1/system/info.
type SystemInfo struct {
	Version               string  `json:"version"`
	TargetArch            string  `json:"target_arch"`
	TargetOS              string  `json:"target_os"`
	ConfigPath            string  `json:"config_path"`
	ConfigHash            string  `json:"config_hash"`
	ConfigReloadCount     int     `json:"config_reload_count"`
	ProcessStartedAtEpoch int64   `json:"process_started_at_epoch_secs"`
	UptimeSeconds         float64 `json:"uptime_seconds"`
}

// SystemInfo fetches /v1/system/info.
func (c *Client) SystemInfo(ctx context.Context) (SystemInfo, error) {
	var out SystemInfo
	_, err := c.do(ctx, http.MethodGet, "/v1/system/info", nil, &out)
	return out, err
}

// ConfigSnapshot is the live configuration and its revision.
type ConfigSnapshot struct {
	Data     map[string]any
	Revision string
}

// GetConfig fetches the live configuration.
func (c *Client) GetConfig(ctx context.Context) (ConfigSnapshot, error) {
	var data map[string]any
	rev, err := c.do(ctx, http.MethodGet, "/v1/config", nil, &data)
	return ConfigSnapshot{Data: data, Revision: rev}, err
}

// ValidateConfig asks telemt to validate a sparse patch.
func (c *Client) ValidateConfig(ctx context.Context, patch map[string]any) error {
	_, err := c.do(ctx, http.MethodPost, "/v1/config/validate", patch, nil)
	return err
}

// PatchResult is the result of PATCH /v1/config.
type PatchResult struct {
	Revision               string   `json:"revision"`
	ChangedPaths           []string `json:"changed_paths"`
	RuntimeReloadRequired  bool     `json:"runtime_reload_required"`
	ProcessRestartRequired bool     `json:"process_restart_required"`
	DeferredProcessFields  []string `json:"deferred_process_fields"`
	ReloadID               int64    `json:"-"`
}

// PatchConfig applies a sparse patch.
func (c *Client) PatchConfig(ctx context.Context, patch map[string]any, reload bool, ifMatch string) (PatchResult, error) {
	path := "/v1/config"
	if reload {
		path += "?reload=instant"
	}
	var data struct {
		Revision               string   `json:"revision"`
		ChangedPaths           []string `json:"changed_paths"`
		RuntimeReloadRequired  bool     `json:"runtime_reload_required"`
		ProcessRestartRequired bool     `json:"process_restart_required"`
		DeferredProcessFields  []string `json:"deferred_process_fields"`
		Reload                 *struct {
			ReloadID int64 `json:"reload_id"`
		} `json:"reload"`
	}
	headers := map[string]string{}
	if ifMatch != "" {
		headers["If-Match"] = ifMatch
	}
	rev, err := c.doHeaders(ctx, http.MethodPatch, path, patch, &data, headers)
	if err != nil {
		return PatchResult{}, err
	}
	out := PatchResult{
		Revision:               data.Revision,
		ChangedPaths:           data.ChangedPaths,
		RuntimeReloadRequired:  data.RuntimeReloadRequired,
		ProcessRestartRequired: data.ProcessRestartRequired,
		DeferredProcessFields:  data.DeferredProcessFields,
	}
	if out.Revision == "" {
		out.Revision = rev
	}
	if data.Reload != nil {
		out.ReloadID = data.Reload.ReloadID
	}
	return out, nil
}

// ReloadResult is a reload status.
type ReloadResult struct {
	ID        int64  `json:"reload_id"`
	State     string `json:"state"`
	Phase     string `json:"phase"`
	ErrorCode string `json:"error_code,omitempty"`
	Warnings  int    `json:"warning_count,omitempty"`
}

// Reload triggers POST /v1/system/reload.
func (c *Client) Reload(ctx context.Context) (ReloadResult, error) {
	var data struct {
		ReloadID int64 `json:"reload_id"`
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/system/reload", map[string]any{}, &data)
	if err != nil {
		return ReloadResult{}, err
	}
	return ReloadResult{ID: data.ReloadID}, nil
}

// ReloadStatus fetches /v1/system/reload/{id}.
func (c *Client) ReloadStatus(ctx context.Context, id int64) (ReloadResult, error) {
	var out ReloadResult
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v1/system/reload/%d", id), nil, &out)
	if out.ID == 0 {
		out.ID = id
	}
	return out, err
}

// WaitReload polls a reload until it finishes.
func (c *Client) WaitReload(ctx context.Context, id int64, timeout time.Duration) (ReloadResult, error) {
	deadline := time.Now().Add(timeout)
	for {
		st, err := c.ReloadStatus(ctx, id)
		if err != nil {
			return st, err
		}
		switch strings.ToLower(st.State) {
		case "completed", "succeeded", "success", "applied", "done":
			return st, nil
		case "failed", "error", "rejected", "rolled_back":
			if st.ErrorCode != "" {
				return st, fmt.Errorf("перезагрузка telemt не удалась: %s", st.ErrorCode)
			}
			return st, errors.New("перезагрузка telemt не удалась")
		}
		if time.Now().After(deadline) {
			return st, errors.New("таймаут ожидания перезагрузки telemt")
		}
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// StatsSummary is /v1/stats/summary.
type StatsSummary struct {
	UptimeSeconds       float64 `json:"uptime_seconds"`
	ConnectionsTotal    int64   `json:"connections_total"`
	ConnectionsBadTotal int64   `json:"connections_bad_total"`
	ConfiguredUsers     int     `json:"configured_users"`
}

// StatsSummary fetches /v1/stats/summary.
func (c *Client) StatsSummary(ctx context.Context) (StatsSummary, error) {
	var out StatsSummary
	_, err := c.do(ctx, http.MethodGet, "/v1/stats/summary", nil, &out)
	return out, err
}

// UserActiveIPs is /v1/stats/users/active-ips element.
type UserActiveIPs struct {
	Username  string   `json:"username"`
	ActiveIPs []string `json:"active_ips"`
}

// ActiveIPs fetches active IPs.
func (c *Client) ActiveIPs(ctx context.Context) ([]UserActiveIPs, error) {
	var out []UserActiveIPs
	_, err := c.do(ctx, http.MethodGet, "/v1/stats/users/active-ips", nil, &out)
	return out, err
}

// UserQuota is a quota entry.
type UserQuota struct {
	Username       string `json:"username"`
	DataQuotaBytes uint64 `json:"data_quota_bytes"`
	UsedBytes      uint64 `json:"used_bytes"`
	LastResetEpoch uint64 `json:"last_reset_epoch_secs"`
}

// UsersQuota fetches quota usage.
func (c *Client) UsersQuota(ctx context.Context) ([]UserQuota, error) {
	var data struct {
		Users []UserQuota `json:"users"`
	}
	_, err := c.do(ctx, http.MethodGet, "/v1/stats/users/quota", nil, &data)
	return data.Users, err
}

// Links are links returned by telemt.
type Links struct {
	Classic []string `json:"classic"`
	Secure  []string `json:"secure"`
	TLS     []string `json:"tls"`
}

// User is a telemt proxy user.
type User struct {
	Username           string   `json:"username"`
	Enabled            bool     `json:"enabled"`
	InRuntime          bool     `json:"in_runtime"`
	UserADTag          *string  `json:"user_ad_tag"`
	MaxTCPConns        *int64   `json:"max_tcp_conns"`
	MaxUniqueIPs       *int64   `json:"max_unique_ips"`
	ExpirationRFC3339  *string  `json:"expiration_rfc3339"`
	DataQuotaBytes     *int64   `json:"data_quota_bytes"`
	QuotaPeriod        any      `json:"quota_period"`
	RateLimitUpBPS     *int64   `json:"rate_limit_up_bps"`
	RateLimitDownBPS   *int64   `json:"rate_limit_down_bps"`
	CurrentConnections int64    `json:"current_connections"`
	ActiveUniqueIPs    int64    `json:"active_unique_ips"`
	ActiveUniqueIPList []string `json:"active_unique_ips_list"`
	RecentUniqueIPList []string `json:"recent_unique_ips_list"`
	TotalOctets        int64    `json:"total_octets"`
	Links              *Links   `json:"links"`
}

// ListUsers fetches all users.
func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	var out []User
	_, err := c.do(ctx, http.MethodGet, "/v1/users", nil, &out)
	return out, err
}

// CreateUserRequest is POST /v1/users body.
type CreateUserRequest struct {
	Username          string `json:"username"`
	Secret            string `json:"secret,omitempty"`
	UserADTag         string `json:"user_ad_tag,omitempty"`
	MaxTCPConns       *int64 `json:"max_tcp_conns,omitempty"`
	ExpirationRFC3339 string `json:"expiration_rfc3339,omitempty"`
	DataQuotaBytes    *int64 `json:"data_quota_bytes,omitempty"`
	RateLimitUpBPS    *int64 `json:"rate_limit_up_bps,omitempty"`
	RateLimitDownBPS  *int64 `json:"rate_limit_down_bps,omitempty"`
	MaxUniqueIPs      *int64 `json:"max_unique_ips,omitempty"`
	Enabled           *bool  `json:"enabled,omitempty"`
}

// CreateUserResponse is POST /v1/users response.
type CreateUserResponse struct {
	User   User   `json:"user"`
	Secret string `json:"secret"`
}

// CreateUser creates a user.
func (c *Client) CreateUser(ctx context.Context, req CreateUserRequest) (CreateUserResponse, error) {
	var out CreateUserResponse
	_, err := c.do(ctx, http.MethodPost, "/v1/users", req, &out)
	return out, err
}

// PatchUser applies a sparse patch to a user. Use nil values in the map to
// remove optional fields; omit keys to keep them unchanged.
func (c *Client) PatchUser(ctx context.Context, username string, patch map[string]any) (User, error) {
	var out User
	_, err := c.do(ctx, http.MethodPatch, "/v1/users/"+url.PathEscape(username), patch, &out)
	return out, err
}

// DeleteUser removes a user.
func (c *Client) DeleteUser(ctx context.Context, username string) error {
	_, err := c.do(ctx, http.MethodDelete, "/v1/users/"+url.PathEscape(username), nil, nil)
	return err
}

// RotateSecret rotates a user's secret.
func (c *Client) RotateSecret(ctx context.Context, username, secret string) (string, error) {
	body := map[string]any{}
	if secret != "" {
		body["secret"] = secret
	}
	var data struct {
		Secret string `json:"secret"`
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/users/"+url.PathEscape(username)+"/rotate-secret", body, &data)
	return data.Secret, err
}

// EnableUser enables a user.
func (c *Client) EnableUser(ctx context.Context, username string) error {
	_, err := c.do(ctx, http.MethodPost, "/v1/users/"+url.PathEscape(username)+"/enable", nil, nil)
	return err
}

// DisableUser disables a user.
func (c *Client) DisableUser(ctx context.Context, username string) error {
	_, err := c.do(ctx, http.MethodPost, "/v1/users/"+url.PathEscape(username)+"/disable", nil, nil)
	return err
}

// ResetQuota resets a user's quota.
func (c *Client) ResetQuota(ctx context.Context, username string) error {
	_, err := c.do(ctx, http.MethodPost, "/v1/users/"+url.PathEscape(username)+"/reset-quota", nil, nil)
	return err
}
