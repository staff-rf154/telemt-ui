package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/staff-rf154/telemt-ui/internal/tlscert"
)

const (
	tlsModeSetting = "tls.mode"
	tlsUploadLimit = 1 << 20
)

type tlsSettingsDTO struct {
	Mode     string        `json:"mode"`
	CertPath string        `json:"cert_path"`
	KeyPath  string        `json:"key_path"`
	Source   string        `json:"source"`
	Cert     *tlscert.Info `json:"cert,omitempty"`
}

func (s *Server) tlsDir() string {
	if s.cfg != nil && s.cfg.TLSDir != "" {
		return s.cfg.TLSDir
	}
	return "/var/lib/telemt-ui/tls"
}

// currentTLSMode returns the saved mode and where it came from.
func (s *Server) currentTLSMode(ctx context.Context) (mode, source string) {
	if s.store != nil {
		if v, err := s.store.GetSetting(ctx, tlsModeSetting); err == nil {
			if v = strings.TrimSpace(v); v != "" {
				return v, "db"
			}
		}
	}
	if s.cfg != nil && s.cfg.TLSCert != "" && s.cfg.TLSKey != "" {
		if strings.Contains(s.cfg.TLSCert, "custom-") {
			return "custom", "env"
		}
		return "selfsigned", "env"
	}
	return "none", "none"
}

func (s *Server) tlsStatus(ctx context.Context) tlsSettingsDTO {
	mode, source := s.currentTLSMode(ctx)
	out := tlsSettingsDTO{Mode: mode, Source: source}
	certPath, keyPath := tlscert.Paths(s.tlsDir(), mode)
	if source == "env" && s.cfg != nil {
		certPath, keyPath = s.cfg.TLSCert, s.cfg.TLSKey
	}
	out.CertPath, out.KeyPath = certPath, keyPath
	if certPath != "" {
		if info, err := tlscert.ParseFile(certPath); err == nil {
			out.Cert = &info
		}
	}
	return out
}

func (s *Server) selfSignedHost() string {
	if s.cfg != nil && strings.TrimSpace(s.cfg.PublicHost) != "" {
		return strings.TrimSpace(s.cfg.PublicHost)
	}
	return "localhost"
}

func (s *Server) handleGetTLSSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.tlsStatus(r.Context()))
}

func (s *Server) handleSetTLSSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	switch mode {
	case "none", "selfsigned", "custom":
	default:
		writeFieldErr(w, http.StatusBadRequest, "Проверьте режим", map[string]string{
			"mode": "Допустимо: none, selfsigned, custom",
		})
		return
	}

	certPath, keyPath := tlscert.Paths(s.tlsDir(), mode)
	switch mode {
	case "selfsigned":
		if err := tlscert.EnsureSelfSigned(certPath, keyPath, s.selfSignedHost()); err != nil {
			writeErr(w, http.StatusInternalServerError, "tls_generate_failed", "Не удалось создать сертификат: "+err.Error())
			return
		}
	case "custom":
		if _, err := os.Stat(certPath); err != nil {
			writeErr(w, http.StatusBadRequest, "certificate_missing", "Сначала загрузите сертификат и ключ")
			return
		}
		if _, err := os.Stat(keyPath); err != nil {
			writeErr(w, http.StatusBadRequest, "certificate_missing", "Сначала загрузите сертификат и ключ")
			return
		}
	}

	if err := s.store.SetSetting(r.Context(), tlsModeSetting, mode, "string", userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить режим TLS")
		return
	}
	s.audit(r, "settings.tls", mode, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"settings":         s.tlsStatus(r.Context()),
	})
	s.scheduleRestart()
}

func (s *Server) handleUploadTLS(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*tlsUploadLimit)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "Ожидается multipart-загрузка сертификата и ключа")
		return
	}
	certPEM, err := readUploadedFile(r, "cert")
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте сертификат", map[string]string{"cert": err.Error()})
		return
	}
	keyPEM, err := readUploadedFile(r, "key")
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте ключ", map[string]string{"key": err.Error()})
		return
	}
	if _, err := tlscert.ValidatePair(certPEM, keyPEM); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_certificate", "Сертификат и ключ не подходят: "+err.Error())
		return
	}

	dir := s.tlsDir()
	certPath, keyPath := tlscert.Paths(dir, "custom")
	if err := tlscert.WritePair(certPath, keyPath, certPEM, keyPEM); err != nil {
		writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось сохранить сертификат: "+err.Error())
		return
	}
	if err := s.store.SetSetting(r.Context(), tlsModeSetting, "custom", "string", userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить режим TLS")
		return
	}
	s.audit(r, "settings.tls.upload", certPath, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"settings":         s.tlsStatus(r.Context()),
	})
	s.scheduleRestart()
}

func readUploadedFile(r *http.Request, field string) ([]byte, error) {
	file, _, err := r.FormFile(field)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return nil, errors.New("файл не выбран")
		}
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, tlsUploadLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("файл пуст")
	}
	if len(data) > tlsUploadLimit {
		return nil, errors.New("файл больше 1 МиБ")
	}
	return data, nil
}
