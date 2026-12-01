package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/links"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

type telemtStatusDTO struct {
	APIURL       string                     `json:"api_url"`
	TokenSet     bool                       `json:"token_set"`
	Connected    bool                       `json:"connected"`
	Version      string                     `json:"version,omitempty"`
	Error        string                     `json:"error,omitempty"`
	Capabilities *telemtclient.Capabilities `json:"capabilities,omitempty"`
}

func (s *Server) storedTelemt(ctx context.Context) (string, string) {
	apiURL, token := "", ""
	if s.cfg != nil {
		apiURL, token = s.cfg.TelemtAPIURL, s.cfg.TelemtAPIToken
	}
	if s.store == nil {
		return apiURL, token
	}
	ts, err := s.store.GetTelemtSettings(ctx)
	if err != nil {
		return apiURL, token
	}
	if ts.APIURL != "" {
		apiURL = ts.APIURL
	}
	if len(ts.TokenEnc) > 0 && s.secrets != nil {
		if plain, err := s.secrets.DecryptString(ts.TokenEnc); err == nil && plain != "" {
			token = plain
		}
	}
	return apiURL, token
}

func (s *Server) telemtStatus(ctx context.Context) telemtStatusDTO {
	apiURL, token := s.storedTelemt(ctx)
	out := telemtStatusDTO{APIURL: apiURL, TokenSet: token != ""}
	if s.telemt == nil || apiURL == "" || token == "" {
		return out
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	caps, err := s.telemt.Capabilities(cctx)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Connected = true
	out.Version = caps.SoftwareVersion
	out.Capabilities = &caps
	return out
}

func (s *Server) handleGetTelemtSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.telemtStatus(r.Context()))
}

func (s *Server) handleSetTelemtSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		APIURL string `json:"api_url"`
		Token  string `json:"token"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	apiURL, err := normalizeAPIURL(body.APIURL)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте адрес", map[string]string{"api_url": err.Error()})
		return
	}
	oldURL, oldToken := s.storedTelemt(r.Context())
	token := strings.TrimSpace(body.Token)
	if token == "" {
		token = oldToken
	}
	if token == "" {
		writeFieldErr(w, http.StatusBadRequest, "Укажите токен", map[string]string{"token": "Токен Control API обязателен"})
		return
	}
	if s.secrets == nil {
		writeErr(w, http.StatusServiceUnavailable, "secrets_unavailable", "Шифрование секретов не настроено")
		return
	}
	enc, err := s.secrets.EncryptString(token)
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать токен")
		return
	}
	if err := s.store.SetTelemtSettings(r.Context(), apiURL, enc, userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить настройки telemt")
		return
	}
	if s.telemt != nil {
		s.telemt.Configure(apiURL, token)
	}
	_ = s.store.SetSetting(r.Context(), "telemt.onboarded", "true", "bool", userFrom(r.Context()).Username)
	_ = oldURL
	s.audit(r, "settings.telemt", "telemt", "")
	writeJSON(w, http.StatusOK, s.telemtStatus(r.Context()))
}

func (s *Server) handleCheckTelemt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		APIURL string `json:"api_url"`
		Token  string `json:"token"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	apiURL, err := normalizeAPIURL(body.APIURL)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте адрес", map[string]string{"api_url": err.Error()})
		return
	}
	token := strings.TrimSpace(body.Token)
	if token == "" {
		_, token = s.storedTelemt(r.Context())
	}
	client := telemtclient.New(apiURL, token, 5*time.Second)
	cctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	caps, err := client.Capabilities(cctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"connected": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connected": true, "version": caps.SoftwareVersion, "capabilities": caps,
	})
}

func normalizeAPIURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("адрес Control API обязателен")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("некорректный URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("URL должен начинаться с http:// или https://")
	}
	if u.Host == "" {
		return "", errors.New("в URL отсутствует хост")
	}
	if u.User != nil {
		return "", errors.New("URL не должен содержать логин или пароль")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

type linkSettingsDTO struct {
	UI        links.Settings `json:"ui"`
	Env       links.Settings `json:"env"`
	Telemt    links.Settings `json:"telemt"`
	Effective links.Settings `json:"effective"`
	Preview   string         `json:"preview,omitempty"`
}

func (s *Server) handleGetLinkSettings(w http.ResponseWriter, r *http.Request) {
	ui := links.Settings{}
	if v, err := s.store.GetLinkSettings(r.Context()); err == nil {
		ui = links.Settings{Host: v.Host, Port: v.Port, Source: "ui"}
	}
	env := links.Settings{}
	if s.cfg != nil && s.cfg.PublicHost != "" {
		env = links.Settings{Host: s.cfg.PublicHost, Port: s.cfg.PublicPort, Source: "env"}
	}
	tl := s.telemtLinkSettings(r.Context())
	auto := links.DetectHost()
	effective := links.Effective(ui.Host, ui.Port, env.Host, env.Port, tl.Host, tl.Port, auto)
	if effective.Port == 0 {
		effective.Port = 443
	}
	out := linkSettingsDTO{UI: ui, Env: env, Telemt: tl, Effective: effective}
	if userFrom(r.Context()).Role == "admin" {
		if c, err := s.firstClient(r.Context()); err == nil && len(c.SecretEnc) > 0 && s.secrets != nil {
			if secret, err := s.secrets.DecryptString(c.SecretEnc); err == nil {
				out.Preview = links.Build(effective.Host, effective.Port, s.linkSecret(r.Context(), secret))
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) telemtLinkSettings(ctx context.Context) links.Settings {
	if s.telemt == nil || s.telemt.BaseURL() == "" || s.telemt.Token() == "" {
		return links.Settings{Source: "telemt"}
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	snap, err := s.telemt.GetConfig(cctx)
	if err != nil {
		return links.Settings{Source: "telemt"}
	}
	general, _ := snap.Data["general"].(map[string]any)
	l, _ := general["links"].(map[string]any)
	host, _ := l["public_host"].(string)
	port := 0
	switch v := l["public_port"].(type) {
	case float64:
		port = int(v)
	case int:
		port = v
	case int64:
		port = int(v)
	}
	return links.Settings{Host: host, Port: port, Source: "telemt"}
}

const fakeTLSCacheTTL = 30 * time.Second

// fakeTLSSettings returns the masking domain and whether Fake-TLS is on.
// The live telemt config is authoritative; env TELEMT_TLS_DOMAIN is a fallback.
func (s *Server) fakeTLSSettings(ctx context.Context) (string, bool) {
	s.tlsMu.Lock()
	if s.tlsValid && time.Since(s.tlsFetched) < fakeTLSCacheTTL {
		domain, enabled := s.tlsDomain, s.tlsEnabled
		s.tlsMu.Unlock()
		return domain, enabled
	}
	s.tlsMu.Unlock()

	domain, enabled, ok := "", false, false
	if s.telemt != nil && s.telemt.BaseURL() != "" && s.telemt.Token() != "" {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		snap, err := s.telemt.GetConfig(cctx)
		cancel()
		if err == nil {
			if censorship, ok2 := snap.Data["censorship"].(map[string]any); ok2 {
				if v, ok3 := censorship["tls_domain"].(string); ok3 {
					domain = strings.TrimSpace(v)
				}
			}
			if general, ok2 := snap.Data["general"].(map[string]any); ok2 {
				if modes, ok3 := general["modes"].(map[string]any); ok3 {
					if v, ok4 := modes["tls"].(bool); ok4 {
						enabled = v
					}
				}
			}
			ok = true
		}
	}
	if ok {
		s.tlsMu.Lock()
		s.tlsDomain, s.tlsEnabled, s.tlsFetched, s.tlsValid = domain, enabled, time.Now(), true
		s.tlsMu.Unlock()
		return domain, enabled
	}
	if s.cfg != nil && s.cfg.TelemtTLSDomain != "" {
		return s.cfg.TelemtTLSDomain, true
	}
	return "", false
}

// linkSecret converts a raw client secret into the link secret, adding the
// Fake-TLS prefix and domain suffix when Fake-TLS mode is enabled.
func (s *Server) linkSecret(ctx context.Context, secret string) string {
	if secret == "" {
		return ""
	}
	domain, enabled := s.fakeTLSSettings(ctx)
	if !enabled {
		return secret
	}
	return links.FakeTLSSecret(secret, domain)
}

func (s *Server) handleSetLinkSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	host, err := links.NormalizeHost(body.Host)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте адрес", map[string]string{"host": err.Error()})
		return
	}
	if err := links.ValidatePort(body.Port); err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте порт", map[string]string{"port": err.Error()})
		return
	}
	if err := s.store.SetLinkSettings(r.Context(), host, body.Port, userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить адрес ссылок")
		return
	}
	s.audit(r, "settings.links", "links", "")
	s.handleGetLinkSettings(w, r)
}

func (s *Server) handleGetPrivacy(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetPrivacySettings(r.Context())
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.storeError(w, err, "Не удалось получить настройки приватности")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"viewer_show_ip": p.ViewerShowIP})
}

func (s *Server) handleSetPrivacy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ViewerShowIP bool `json:"viewer_show_ip"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.store.SetPrivacySettings(r.Context(), body.ViewerShowIP, userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить настройки приватности")
		return
	}
	s.audit(r, "settings.privacy", "privacy", "")
	writeJSON(w, http.StatusOK, map[string]any{"viewer_show_ip": body.ViewerShowIP})
}
