package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/auth"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxSession
)

const sessionCookie = "telemt_ui_session"

func userFrom(ctx context.Context) store.User {
	u, _ := ctx.Value(ctxUser).(store.User)
	return u
}

func sessionFrom(ctx context.Context) store.Session {
	s, _ := ctx.Value(ctxSession).(store.Session)
	return s
}

func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || cookie.Value == "" {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "Требуется вход")
			return
		}
		swu, err := s.store.GetSessionByTokenHash(r.Context(), auth.HashToken(cookie.Value))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				s.clearSessionCookie(w)
				writeErr(w, http.StatusUnauthorized, "unauthorized", "Сессия истекла")
				return
			}
			s.log.Printf("httpapi: session lookup: %v", err)
			writeErr(w, http.StatusInternalServerError, "internal", "Ошибка проверки сессии")
			return
		}
		if swu.User.Disabled {
			_ = s.store.DeleteSession(r.Context(), swu.Session.ID)
			s.clearSessionCookie(w)
			writeErr(w, http.StatusForbidden, "disabled", "Учётная запись отключена")
			return
		}
		if time.Now().UTC().After(swu.Session.ExpiresAt) {
			_ = s.store.DeleteSession(r.Context(), swu.Session.ID)
			s.clearSessionCookie(w)
			writeErr(w, http.StatusUnauthorized, "unauthorized", "Сессия истекла")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if r.Header.Get("X-CSRF-Token") != swu.Session.CSRF {
				writeErr(w, http.StatusForbidden, "csrf", "Неверный CSRF-токен; обновите страницу")
				return
			}
			if !sameOrigin(r) {
				writeErr(w, http.StatusForbidden, "origin", "Запрос с недопустимого источника")
				return
			}
		}
		_ = s.store.TouchSession(r.Context(), swu.Session.ID)
		ctx := context.WithValue(r.Context(), ctxUser, swu.User)
		ctx = context.WithValue(ctx, ctxSession, swu.Session)
		next(w, r.WithContext(ctx))
	})
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.Handler {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()).Role != "admin" {
			writeErr(w, http.StatusForbidden, "forbidden", "Нужны права администратора")
			return
		}
		next(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := parseOrigin(origin)
	if err != nil {
		return false
	}
	host := r.Host
	if host == "" {
		return false
	}
	return strings.EqualFold(u, host)
}

func parseOrigin(origin string) (string, error) {
	if i := strings.Index(origin, "://"); i >= 0 {
		rest := origin[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			rest = rest[:j]
		}
		return rest, nil
	}
	return "", fmt.Errorf("invalid origin")
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies(),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) secureCookies() bool {
	if s.cfg == nil {
		return false
	}
	return strings.HasPrefix(s.cfg.BaseURL, "https://") || (s.cfg.TLSCert != "" && s.cfg.TLSKey != "")
}

func (s *Server) createSession(ctx context.Context, user store.User, ip, ua string) (store.Session, string, error) {
	token, err := auth.NewToken(32)
	if err != nil {
		return store.Session{}, "", err
	}
	csrf, err := auth.NewToken(32)
	if err != nil {
		return store.Session{}, "", err
	}
	sess, err := s.store.CreateSession(ctx, user.ID, auth.HashToken(token), csrf, ip, ua, time.Now().UTC().Add(s.sessionTTL()))
	if err != nil {
		return store.Session{}, "", err
	}
	return sess, token, nil
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return host
	}
	if s.isTrusted(addr) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if ip, e := netip.ParseAddr(first); e == nil {
				return ip.String()
			}
		}
	}
	return addr.String()
}

func (s *Server) isTrusted(addr netip.Addr) bool {
	for _, p := range s.trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) isAllowed(addr netip.Addr) bool {
	if len(s.allowed) == 0 {
		return true
	}
	for _, p := range s.allowed {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) cidrMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := s.clientIP(r)
		addr, err := netip.ParseAddr(ip)
		if err != nil || !s.isAllowed(addr) {
			writeErr(w, http.StatusForbidden, "ip_denied", "Доступ с этого IP запрещён (TELEMT_UI_ALLOWED_CIDRS)")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Printf("httpapi: panic on %s %s: %v", r.Method, r.URL.Path, rec)
				writeErr(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) apiHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/metrics") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = "other"
		}
		s.metrics.HTTPRequests.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
		s.metrics.HTTPDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error  string            `json:"error"`
	Code   string            `json:"code,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Error: msg, Code: code})
}

func writeFieldErr(w http.ResponseWriter, status int, msg string, fields map[string]string) {
	writeJSON(w, status, apiError{Error: msg, Code: "validation", Fields: fields})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "Пустое тело запроса")
		return false
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := dec.Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "Некорректный JSON: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeErr(w, http.StatusBadRequest, "bad_request", "В теле запроса должен быть один JSON-объект")
		return false
	}
	return true
}

func (s *Server) requireSecrets(w http.ResponseWriter) bool {
	if s.secrets == nil {
		writeErr(w, http.StatusServiceUnavailable, "secrets_unavailable", "Шифрование секретов не настроено (TELEMT_UI_SECRET_KEY)")
		return false
	}
	return true
}

func (s *Server) audit(r *http.Request, action, target, details string) {
	u := userFrom(r.Context())
	ip := s.clientIP(r)
	country := ""
	if s.geo != nil {
		country = s.geo.Lookup(ip).CountryCode
	}
	if err := s.store.AppendAudit(r.Context(), store.AuditEvent{
		ActorID: u.ID, ActorUsername: u.Username, ActorIP: ip, ActorCountry: country,
		Action: action, Target: target, Details: details,
	}); err != nil {
		s.log.Printf("httpapi: audit %s: %v", action, err)
	}
}

func (s *Server) auditActor(ctx context.Context, actor, action, target, details string) {
	if err := s.store.AppendAudit(ctx, store.AuditEvent{
		ActorUsername: actor, Action: action, Target: target, Details: details,
	}); err != nil {
		s.log.Printf("httpapi: audit %s: %v", action, err)
	}
}

func (s *Server) auditAnon(r *http.Request, username, action, target, details string) {
	ip := s.clientIP(r)
	country := ""
	if s.geo != nil {
		country = s.geo.Lookup(ip).CountryCode
	}
	if err := s.store.AppendAudit(r.Context(), store.AuditEvent{
		ActorUsername: username, ActorIP: ip, ActorCountry: country,
		Action: action, Target: target, Details: details,
	}); err != nil {
		s.log.Printf("httpapi: audit %s: %v", action, err)
	}
}

func (s *Server) telemtError(w http.ResponseWriter, err error) {
	var apiErr *telemtclient.APIError
	if errors.As(err, &apiErr) {
		status := http.StatusBadGateway
		switch apiErr.Status {
		case http.StatusConflict:
			status = http.StatusConflict
		case http.StatusUnauthorized, http.StatusForbidden:
			status = http.StatusBadGateway
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			status = http.StatusBadRequest
		case http.StatusNotFound:
			status = http.StatusNotFound
		}
		writeErr(w, status, "telemt", apiErr.Message)
		return
	}
	writeErr(w, http.StatusBadGateway, "telemt", err.Error())
}

func (s *Server) storeError(w http.ResponseWriter, err error, msg string) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", msg)
		return
	}
	s.log.Printf("httpapi: %s: %v", msg, err)
	writeErr(w, http.StatusInternalServerError, "internal", msg)
}
