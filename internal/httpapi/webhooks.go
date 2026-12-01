package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/webhook"
)

type webhookDTO struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Enabled   bool      `json:"enabled"`
	Events    []string  `json:"events"`
	SecretSet bool      `json:"secret_set"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func webhookToDTO(e store.WebhookEndpoint) webhookDTO {
	return webhookDTO{
		ID: e.ID, URL: e.URL, Enabled: e.Enabled, Events: e.Events,
		SecretSet: len(e.SecretEnc) > 0, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	eps, err := s.store.ListWebhookEndpoints(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить вебхуки")
		return
	}
	out := make([]webhookDTO, 0, len(eps))
	for _, e := range eps {
		out = append(out, webhookToDTO(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": out})
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	var body struct {
		URL     string   `json:"url"`
		Secret  string   `json:"secret"`
		Enabled *bool    `json:"enabled"`
		Events  []string `json:"events"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := webhook.ValidateURL(body.URL); err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте URL", map[string]string{"url": err.Error()})
		return
	}
	secret := strings.TrimSpace(body.Secret)
	if secret == "" {
		var err error
		secret, err = auth.NewSecret()
		if err != nil {
			s.storeError(w, err, "Не удалось создать секрет")
			return
		}
	}
	enc, err := s.secrets.EncryptString(secret)
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать секрет")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	ep, err := s.store.UpsertWebhookEndpoint(r.Context(), store.WebhookEndpoint{
		URL: body.URL, SecretEnc: enc, Enabled: enabled, Events: cleanEvents(body.Events),
	})
	if err != nil {
		s.storeError(w, err, "Не удалось сохранить вебхук")
		return
	}
	s.audit(r, "webhook.created", ep.ID, "")
	writeJSON(w, http.StatusCreated, map[string]any{"endpoint": webhookToDTO(ep), "secret": secret})
}

func (s *Server) handleUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireSecrets(w) {
		return
	}
	id := r.PathValue("id")
	existing, err := s.store.GetWebhookEndpoint(r.Context(), id)
	if err != nil {
		s.storeError(w, err, "Вебхук не найден")
		return
	}
	var body struct {
		URL     *string   `json:"url"`
		Secret  *string   `json:"secret"`
		Enabled *bool     `json:"enabled"`
		Events  *[]string `json:"events"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.URL != nil {
		if err := webhook.ValidateURL(*body.URL); err != nil {
			writeFieldErr(w, http.StatusBadRequest, "Проверьте URL", map[string]string{"url": err.Error()})
			return
		}
		existing.URL = *body.URL
	}
	if body.Secret != nil && strings.TrimSpace(*body.Secret) != "" {
		enc, err := s.secrets.EncryptString(strings.TrimSpace(*body.Secret))
		if err != nil {
			s.storeError(w, err, "Не удалось зашифровать секрет")
			return
		}
		existing.SecretEnc = enc
	}
	if body.Enabled != nil {
		existing.Enabled = *body.Enabled
	}
	if body.Events != nil {
		existing.Events = cleanEvents(*body.Events)
	}
	ep, err := s.store.UpsertWebhookEndpoint(r.Context(), existing)
	if err != nil {
		s.storeError(w, err, "Не удалось сохранить вебхук")
		return
	}
	s.audit(r, "webhook.updated", ep.ID, "")
	writeJSON(w, http.StatusOK, webhookToDTO(ep))
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteWebhookEndpoint(r.Context(), id); err != nil {
		s.storeError(w, err, "Не удалось удалить вебхук")
		return
	}
	s.audit(r, "webhook.deleted", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTestWebhook(w http.ResponseWriter, r *http.Request) {
	ep, err := s.store.GetWebhookEndpoint(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err, "Вебхук не найден")
		return
	}
	if s.webhooks == nil {
		writeErr(w, http.StatusServiceUnavailable, "webhooks_unavailable", "Вебхуки не настроены")
		return
	}
	if err := s.webhooks.Test(r.Context(), ep); err != nil {
		writeErr(w, http.StatusBadGateway, "webhook_failed", err.Error())
		return
	}
	s.audit(r, "webhook.test", ep.ID, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleWebhookLog(w http.ResponseWriter, r *http.Request) {
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	size := parseIntDefault(r.URL.Query().Get("page_size"), 100)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 500 {
		size = 100
	}
	logs, err := s.store.ListWebhookLog(r.Context(), size, (page-1)*size)
	if err != nil {
		s.storeError(w, err, "Не удалось получить журнал вебхуков")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"log": logs, "page": page, "page_size": size})
}

func cleanEvents(events []string) []string {
	out := make([]string, 0, len(events))
	seen := make(map[string]bool, len(events))
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}
