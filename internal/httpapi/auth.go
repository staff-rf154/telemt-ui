package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

type userDTO struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Role        string     `json:"role"`
	Disabled    bool       `json:"disabled"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	LastIP      string     `json:"last_ip,omitempty"`
	TOTPEnabled bool       `json:"totp_enabled"`
}

func (s *Server) userDTO(ctx context.Context, u store.User) userDTO {
	dto := userDTO{
		ID: u.ID, Username: u.Username, Role: u.Role, Disabled: u.Disabled,
		CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt, LastIP: u.LastIP,
	}
	if t, err := s.store.GetTOTP(ctx, u.ID); err == nil {
		dto.TOTPEnabled = t.Enabled
	}
	return dto
}

type meResponse struct {
	User               userDTO `json:"user"`
	CSRF               string  `json:"csrf_token"`
	OnboardingRequired bool    `json:"onboarding_required"`
	TOTPEnabled        bool    `json:"totp_enabled"`
	ViewerShowIP       bool    `json:"viewer_show_ip"`
	TelemtConfigured   bool    `json:"telemt_configured"`
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось проверить пользователей")
		return
	}
	if count == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"setup_required": true, "authenticated": false})
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusOK, map[string]any{"setup_required": false, "authenticated": false})
		return
	}
	swu, err := s.store.GetSessionByTokenHash(r.Context(), auth.HashToken(cookie.Value))
	if err != nil || swu.User.Disabled || time.Now().UTC().After(swu.Session.ExpiresAt) {
		s.clearSessionCookie(w)
		writeJSON(w, http.StatusOK, map[string]any{"setup_required": false, "authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"setup_required": false,
		"authenticated":  true,
		"user":           s.userDTO(r.Context(), swu.User),
		"csrf_token":     swu.Session.CSRF,
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось проверить пользователей")
		return
	}
	if count > 0 {
		writeErr(w, http.StatusConflict, "setup_done", "Первый администратор уже создан")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	fields := map[string]string{}
	if len(body.Username) < 3 || len(body.Username) > 64 {
		fields["username"] = "Имя пользователя: от 3 до 64 символов"
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		fields["password"] = err.Error()
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте поля", fields)
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		s.storeError(w, err, "Не удалось создать пароль")
		return
	}
	user, err := s.store.CreateUser(r.Context(), body.Username, hash, "admin")
	if err != nil {
		if errors.Is(err, store.ErrUserExists) {
			writeErr(w, http.StatusConflict, "exists", "Такое имя уже занято")
			return
		}
		s.storeError(w, err, "Не удалось создать администратора")
		return
	}
	sess, token, err := s.createSession(r.Context(), user, s.clientIP(r), r.UserAgent())
	if err != nil {
		s.storeError(w, err, "Не удалось создать сессию")
		return
	}
	_ = s.store.UpdateUserLastLogin(r.Context(), user.ID, sess.IP)
	s.setSessionCookie(w, token, sess.ExpiresAt)
	s.auditAnon(r, user.Username, "auth.setup", user.Username, "Создан первый администратор")
	writeJSON(w, http.StatusCreated, meResponse{
		User: s.userDTO(r.Context(), user), CSRF: sess.CSRF, OnboardingRequired: true,
		TelemtConfigured: s.telemtConfigured(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	ip := s.clientIP(r)
	key := ip + "|" + strings.ToLower(body.Username)
	since := time.Now().UTC().Add(-15 * time.Minute)
	if n, _ := s.store.CountLoginAttempts(r.Context(), key, since); n >= 10 {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток. Повторите через 15 минут")
		return
	}
	fail := func(msg string) {
		_ = s.store.AddLoginAttempt(r.Context(), key, time.Now().UTC())
		s.auditAnon(r, body.Username, "auth.login_failed", body.Username, msg)
		writeErr(w, http.StatusUnauthorized, "invalid_credentials", "Неверное имя пользователя или пароль")
	}
	user, err := s.store.GetUserByUsername(r.Context(), body.Username)
	if err != nil {
		fail("пользователь не найден")
		return
	}
	if user.Disabled {
		fail("учётная запись отключена")
		return
	}
	ok, err := auth.VerifyPassword(user.PasswordHash, body.Password)
	if err != nil || !ok {
		fail("неверный пароль")
		return
	}
	totpState, err := s.store.GetTOTP(r.Context(), user.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.storeError(w, err, "Не удалось проверить 2FA")
		return
	}
	if err == nil && totpState.Enabled {
		if body.TOTPCode == "" {
			writeErr(w, http.StatusUnauthorized, "totp_required", "Введите код двухфакторной аутентификации")
			return
		}
		if !s.verifyTOTP(r.Context(), user.ID, body.TOTPCode) {
			fail("неверный код 2FA")
			return
		}
	}
	sess, token, err := s.createSession(r.Context(), user, ip, r.UserAgent())
	if err != nil {
		s.storeError(w, err, "Не удалось создать сессию")
		return
	}
	_ = s.store.ClearLoginAttempts(r.Context(), key)
	_ = s.store.UpdateUserLastLogin(r.Context(), user.ID, ip)
	s.setSessionCookie(w, token, sess.ExpiresAt)
	s.auditAnon(r, user.Username, "auth.login", user.Username, "")
	writeJSON(w, http.StatusOK, meResponse{
		User: s.userDTO(r.Context(), user), CSRF: sess.CSRF,
		OnboardingRequired: s.onboardingRequired(r), TOTPEnabled: totpState.Enabled,
		ViewerShowIP: s.viewerShowIP(r), TelemtConfigured: s.telemtConfigured(),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r.Context())
	if err := s.store.DeleteSession(r.Context(), sess.ID); err != nil {
		s.log.Printf("httpapi: delete session: %v", err)
	}
	s.clearSessionCookie(w)
	s.audit(r, "auth.logout", userFrom(r.Context()).Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	sess := sessionFrom(r.Context())
	enabled := false
	if t, err := s.store.GetTOTP(r.Context(), u.ID); err == nil {
		enabled = t.Enabled
	}
	writeJSON(w, http.StatusOK, meResponse{
		User: s.userDTO(r.Context(), u), CSRF: sess.CSRF,
		OnboardingRequired: s.onboardingRequired(r), TOTPEnabled: enabled,
		ViewerShowIP: s.viewerShowIP(r), TelemtConfigured: s.telemtConfigured(),
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	u := userFrom(r.Context())
	ok, err := auth.VerifyPassword(u.PasswordHash, body.CurrentPassword)
	if err != nil || !ok {
		writeErr(w, http.StatusBadRequest, "invalid_password", "Текущий пароль неверен")
		return
	}
	if err := auth.ValidatePassword(body.NewPassword); err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте пароль", map[string]string{"new_password": err.Error()})
		return
	}
	hash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		s.storeError(w, err, "Не удалось создать пароль")
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), u.ID, hash); err != nil {
		s.storeError(w, err, "Не удалось обновить пароль")
		return
	}
	sess := sessionFrom(r.Context())
	_ = s.store.DeleteUserSessions(r.Context(), u.ID, sess.ID)
	s.audit(r, "auth.password_changed", u.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTOTPStatus(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	t, err := s.store.GetTOTP(r.Context(), u.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
			return
		}
		s.storeError(w, err, "Не удалось получить 2FA")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": t.Enabled, "confirmed_at": t.ConfirmedAt})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	if s.totpBox == nil {
		writeErr(w, http.StatusServiceUnavailable, "totp_unavailable", "Шифрование 2FA не настроено")
		return
	}
	u := userFrom(r.Context())
	if t, err := s.store.GetTOTP(r.Context(), u.ID); err == nil && t.Enabled {
		writeErr(w, http.StatusConflict, "totp_enabled", "2FA уже включена")
		return
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "telemt-ui", AccountName: u.Username})
	if err != nil {
		s.storeError(w, err, "Не удалось создать 2FA")
		return
	}
	secretEnc, err := s.totpBox.EncryptString(key.Secret())
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать 2FA")
		return
	}
	codes := make([]string, 10)
	for i := range codes {
		code, err := auth.NewToken(6)
		if err != nil {
			s.storeError(w, err, "Не удалось создать резервные коды")
			return
		}
		codes[i] = strings.ToUpper(code)
	}
	raw, _ := json.Marshal(codes)
	recoveryEnc, err := s.totpBox.Encrypt(raw)
	if err != nil {
		s.storeError(w, err, "Не удалось зашифровать резервные коды")
		return
	}
	if err := s.store.SetTOTP(r.Context(), u.ID, secretEnc, false, nil, recoveryEnc); err != nil {
		s.storeError(w, err, "Не удалось сохранить 2FA")
		return
	}
	s.audit(r, "auth.totp_setup", u.Username, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":         key.Secret(),
		"otpauth_url":    key.URL(),
		"recovery_codes": codes,
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	if s.totpBox == nil {
		writeErr(w, http.StatusServiceUnavailable, "totp_unavailable", "Шифрование 2FA не настроено")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	u := userFrom(r.Context())
	t, err := s.store.GetTOTP(r.Context(), u.ID)
	if err != nil {
		s.storeError(w, err, "Сначала настройте 2FA")
		return
	}
	if t.Enabled {
		writeErr(w, http.StatusConflict, "totp_enabled", "2FA уже включена")
		return
	}
	secret, err := s.totpBox.DecryptString(t.SecretEnc)
	if err != nil {
		s.storeError(w, err, "Не удалось расшифровать 2FA")
		return
	}
	if !totp.Validate(strings.TrimSpace(body.Code), secret) {
		writeErr(w, http.StatusBadRequest, "invalid_code", "Неверный код. Проверьте время на устройстве")
		return
	}
	now := time.Now().UTC()
	if err := s.store.SetTOTP(r.Context(), u.ID, t.SecretEnc, true, &now, t.RecoveryCodesEnc); err != nil {
		s.storeError(w, err, "Не удалось включить 2FA")
		return
	}
	s.audit(r, "auth.totp_enabled", u.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	u := userFrom(r.Context())
	ok, err := auth.VerifyPassword(u.PasswordHash, body.Password)
	if err != nil || !ok {
		writeErr(w, http.StatusBadRequest, "invalid_password", "Пароль неверен")
		return
	}
	if err := s.store.DeleteTOTP(r.Context(), u.ID); err != nil {
		s.storeError(w, err, "Не удалось отключить 2FA")
		return
	}
	s.audit(r, "auth.totp_disabled", u.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) verifyTOTP(ctx context.Context, userID, code string) bool {
	t, err := s.store.GetTOTP(ctx, userID)
	if err != nil || s.totpBox == nil {
		return false
	}
	secret, err := s.totpBox.DecryptString(t.SecretEnc)
	if err != nil {
		return false
	}
	code = strings.TrimSpace(code)
	if totp.Validate(code, secret) {
		return true
	}
	if len(t.RecoveryCodesEnc) == 0 {
		return false
	}
	raw, err := s.totpBox.Decrypt(t.RecoveryCodesEnc)
	if err != nil {
		return false
	}
	var codes []string
	if err := json.Unmarshal(raw, &codes); err != nil {
		return false
	}
	upper := strings.ToUpper(code)
	for i, c := range codes {
		if subtle.ConstantTimeCompare([]byte(strings.ToUpper(c)), []byte(upper)) == 1 {
			codes = append(codes[:i], codes[i+1:]...)
			newRaw, _ := json.Marshal(codes)
			newEnc, err := s.totpBox.Encrypt(newRaw)
			if err == nil {
				_ = s.store.SetTOTP(ctx, userID, t.SecretEnc, t.Enabled, t.ConfirmedAt, newEnc)
			}
			return true
		}
	}
	return false
}

func (s *Server) onboardingRequired(r *http.Request) bool {
	v, err := s.store.GetSetting(r.Context(), "telemt.onboarded")
	return err != nil || v != "true"
}

func (s *Server) viewerShowIP(r *http.Request) bool {
	p, err := s.store.GetPrivacySettings(r.Context())
	if err != nil {
		return false
	}
	return p.ViewerShowIP
}

func (s *Server) telemtConfigured() bool {
	return s.telemt != nil && s.telemt.BaseURL() != "" && s.telemt.Token() != ""
}
