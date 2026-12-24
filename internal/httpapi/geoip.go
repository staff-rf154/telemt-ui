package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

const maxGeoIPUpload = 300 << 20

type geoDBStatusDTO struct {
	Loaded       bool       `json:"loaded"`
	Path         string     `json:"path"`
	Size         int64      `json:"size"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	DatabaseType string     `json:"database_type,omitempty"`
	Source       string     `json:"source,omitempty"`
}

type geoUpdateStatusDTO struct {
	Enabled         bool       `json:"enabled"`
	IntervalSeconds int64      `json:"interval_seconds"`
	Source          string     `json:"source"`
	FallbackSource  string     `json:"fallback_source,omitempty"`
	LastChecked     *time.Time `json:"last_checked,omitempty"`
	LastSuccess     *time.Time `json:"last_success,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
	CityVersion     string     `json:"city_version,omitempty"`
	ASNVersion      string     `json:"asn_version,omitempty"`
}

type geoStatusDTO struct {
	Available bool                `json:"available"`
	BuildTime *time.Time          `json:"build_time,omitempty"`
	City      geoDBStatusDTO      `json:"city"`
	ASN       geoDBStatusDTO      `json:"asn"`
	Update    *geoUpdateStatusDTO `json:"update,omitempty"`
}

func (s *Server) geoDir() string {
	if s.cfg != nil && strings.TrimSpace(s.cfg.GeoIPDir) != "" {
		return strings.TrimSpace(s.cfg.GeoIPDir)
	}
	return "/var/lib/telemt-ui/geoip"
}

func (s *Server) geoConfigPaths() (dir, city, asn string) {
	dir = s.geoDir()
	if s.cfg != nil {
		city = strings.TrimSpace(s.cfg.GeoIPCity)
		asn = strings.TrimSpace(s.cfg.GeoIPASN)
	}
	return dir, city, asn
}

func geoDBStatusDTOFrom(src geo.DBStatus, source string) geoDBStatusDTO {
	out := geoDBStatusDTO{
		Loaded:       src.Loaded,
		Path:         src.Path,
		Size:         src.Size,
		DatabaseType: src.DatabaseType,
		Source:       source,
	}
	if !src.ModTime.IsZero() {
		t := src.ModTime.UTC()
		out.UpdatedAt = &t
	}
	return out
}

func (s *Server) geoStatus() geoStatusDTO {
	out := geoStatusDTO{}
	if s.geo != nil {
		st := s.geo.Status()
		out = geoStatusDTO{
			Available: st.Available,
			City:      geoDBStatusDTOFrom(st.City, s.geoSource("city", st.City.Path)),
			ASN:       geoDBStatusDTOFrom(st.ASN, s.geoSource("asn", st.ASN.Path)),
		}
		if !st.BuildTime.IsZero() {
			t := st.BuildTime.UTC()
			out.BuildTime = &t
		}
	}
	if s.geoUpdater != nil {
		st := s.geoUpdater.Status()
		update := &geoUpdateStatusDTO{
			Enabled:         st.Enabled,
			IntervalSeconds: int64(st.Interval / time.Second),
			Source:          st.Source,
			FallbackSource:  st.FallbackSource,
			LastError:       st.LastError,
			CityVersion:     st.CityVersion,
			ASNVersion:      st.ASNVersion,
		}
		if !st.LastChecked.IsZero() {
			t := st.LastChecked.UTC()
			update.LastChecked = &t
		}
		if !st.LastSuccess.IsZero() {
			t := st.LastSuccess.UTC()
			update.LastSuccess = &t
		}
		out.Update = update
	}
	return out
}

func (s *Server) geoSource(kind, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	dir := s.geoDir()
	autoDir := geo.AutoDir(dir)
	if kind == "city" {
		if samePath(path, geo.CityPath(dir)) {
			return "uploaded"
		}
		if samePath(path, geo.CityV4Path(autoDir)) || samePath(path, geo.CityV6Path(autoDir)) || samePath(path, geo.CityPath(autoDir)) {
			return "auto"
		}
		if s.cfg != nil {
			if samePath(path, s.cfg.GeoIPCity) {
				return "env"
			}
			bundledDir := strings.TrimSpace(s.cfg.GeoIPBundledDir)
			if samePath(path, geo.CityV4Path(bundledDir)) || samePath(path, geo.CityV6Path(bundledDir)) || samePath(path, geo.CityPath(bundledDir)) {
				return "bundled"
			}
		}
		return "custom"
	}
	if samePath(path, geo.ASNPath(dir)) {
		return "uploaded"
	}
	if samePath(path, geo.ASNPath(autoDir)) {
		return "auto"
	}
	if s.cfg != nil {
		if samePath(path, s.cfg.GeoIPASN) {
			return "env"
		}
		if samePath(path, geo.ASNPath(strings.TrimSpace(s.cfg.GeoIPBundledDir))) {
			return "bundled"
		}
	}
	return "custom"
}

func samePath(a, b string) bool {
	b = strings.TrimSpace(b)
	return b != "" && filepath.Clean(a) == filepath.Clean(b)
}

func (s *Server) handleGetGeoIP(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.geoStatus())
}

func normalizeGeoUpdateURL(raw string, required bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if required {
			return "", errors.New("URL источника обязателен")
		}
		return "", nil
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", errors.New("URL не должен содержать пробелы")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("Укажите корректный http(s) URL")
	}
	if u.User != nil {
		return "", errors.New("URL не должен содержать логин или пароль")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (s *Server) handleSetGeoIPUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source          string `json:"source"`
		FallbackSource  string `json:"fallback_source"`
		IntervalSeconds int64  `json:"interval_seconds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	source, err := normalizeGeoUpdateURL(body.Source, true)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте источник обновления", map[string]string{
			"source": err.Error(),
		})
		return
	}
	fallback, err := normalizeGeoUpdateURL(body.FallbackSource, false)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте резервный источник", map[string]string{
			"fallback_source": err.Error(),
		})
		return
	}
	const maxIntervalSeconds = int64((365 * 24 * time.Hour) / time.Second)
	if body.IntervalSeconds < 0 || body.IntervalSeconds > maxIntervalSeconds {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте расписание", map[string]string{
			"interval_seconds": "Интервал должен быть от 0 до 8760 часов",
		})
		return
	}
	settings := store.GeoIPUpdateSettings{
		Source:          source,
		FallbackSource:  fallback,
		IntervalSeconds: body.IntervalSeconds,
	}
	if err := s.store.SetGeoIPUpdateSettings(r.Context(), settings, userFrom(r.Context()).Username); err != nil {
		s.storeError(w, err, "Не удалось сохранить настройки автообновления GeoIP")
		return
	}
	if s.geoUpdater != nil {
		s.geoUpdater.Configure(source, fallback, time.Duration(body.IntervalSeconds)*time.Second)
	}
	s.audit(r, "settings.geoip.update", source, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"settings": s.geoStatus(),
	})
}

func (s *Server) handleCheckGeoIP(w http.ResponseWriter, r *http.Request) {
	if s.geoUpdater == nil {
		writeErr(w, http.StatusServiceUnavailable, "geo_unavailable", "Обновление GeoIP не инициализировано")
		return
	}
	err := s.geoUpdater.CheckNow(r.Context())
	resp := map[string]any{
		"ok":       err == nil,
		"settings": s.geoStatus(),
	}
	if err != nil {
		resp["error"] = err.Error()
	}
	s.audit(r, "settings.geoip.check", "geoip", "")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUploadGeoIP(w http.ResponseWriter, r *http.Request) {
	if s.geo == nil {
		writeErr(w, http.StatusInternalServerError, "geo_unavailable", "GeoIP-резолвер не инициализирован")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxGeoIPUpload+(2<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "Ожидается multipart-загрузка mmdb-файла")
		return
	}

	dir := s.geoDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось создать каталог GeoIP: "+err.Error())
		return
	}

	kind := ""
	tmpPath := ""
	var written int64
	fileFound := false
	cleanup := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}
	defer cleanup()

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeErr(w, http.StatusRequestEntityTooLarge, "file_too_large", "Файл больше 300 МиБ")
				return
			}
			writeErr(w, http.StatusBadRequest, "bad_request", "Некорректная multipart-загрузка: "+err.Error())
			return
		}
		switch part.FormName() {
		case "kind":
			raw, readErr := io.ReadAll(io.LimitReader(part, 32))
			_ = part.Close()
			if readErr != nil {
				writeErr(w, http.StatusBadRequest, "bad_request", "Не удалось прочитать тип базы")
				return
			}
			kind = strings.ToLower(strings.TrimSpace(string(raw)))
		case "file":
			if fileFound {
				_ = part.Close()
				writeErr(w, http.StatusBadRequest, "bad_request", "Можно загрузить только один файл за раз")
				return
			}
			fileFound = true
			tmp, createErr := os.CreateTemp(dir, ".geoip-*.tmp")
			if createErr != nil {
				_ = part.Close()
				writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось создать временный файл: "+createErr.Error())
				return
			}
			tmpPath = tmp.Name()
			n, copyErr := io.Copy(tmp, io.LimitReader(part, maxGeoIPUpload+1))
			closeErr := tmp.Close()
			_ = part.Close()
			written = n
			if copyErr != nil {
				var maxErr *http.MaxBytesError
				if errors.As(copyErr, &maxErr) {
					writeErr(w, http.StatusRequestEntityTooLarge, "file_too_large", "Файл больше 300 МиБ")
					return
				}
				writeErr(w, http.StatusBadRequest, "upload_failed", "Не удалось загрузить файл: "+copyErr.Error())
				return
			}
			if closeErr != nil {
				writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось сохранить временный файл: "+closeErr.Error())
				return
			}
			if written > maxGeoIPUpload {
				writeErr(w, http.StatusRequestEntityTooLarge, "file_too_large", "Файл больше 300 МиБ")
				return
			}
		default:
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
		}
	}

	if kind != "city" && kind != "asn" {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте тип базы", map[string]string{
			"kind": "Укажите city или asn",
		})
		return
	}
	if !fileFound || written == 0 {
		writeFieldErr(w, http.StatusBadRequest, "Файл не выбран", map[string]string{
			"file": "Выберите файл .mmdb",
		})
		return
	}

	dbType, err := geo.Validate(tmpPath, kind)
	if err != nil {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте файл базы", map[string]string{
			"file": err.Error(),
		})
		return
	}

	target := geo.CityPath(dir)
	if kind == "asn" {
		target = geo.ASNPath(dir)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось выставить права на файл: "+err.Error())
		return
	}
	if err := os.Rename(tmpPath, target); err != nil {
		writeErr(w, http.StatusInternalServerError, "upload_failed", "Не удалось сохранить базу: "+err.Error())
		return
	}
	tmpPath = ""

	dir, cityFallback, asnFallback := s.geoConfigPaths()
	bundledDir := ""
	if s.cfg != nil {
		bundledDir = strings.TrimSpace(s.cfg.GeoIPBundledDir)
	}
	paths := geo.ResolvePaths(dir, cityFallback, asnFallback, bundledDir)
	if err := s.geo.Reload(paths); err != nil {
		if s.log != nil {
			s.log.Printf("httpapi: geoip reload: %v", err)
		}
		writeErr(w, http.StatusInternalServerError, "reload_failed", "База сохранена, но не удалось её применить: "+err.Error())
		return
	}

	enriched := 0
	warning := ""
	if s.store != nil {
		n, err := s.store.RefreshIPGeo(r.Context(), func(ip string) store.GeoInfo {
			info := s.geo.Lookup(ip)
			return store.GeoInfo{
				CountryCode: info.CountryCode,
				CountryName: info.CountryName,
				City:        info.City,
				ASN:         info.ASN,
				Operator:    info.Operator,
				Latitude:    info.Latitude,
				Longitude:   info.Longitude,
			}
		})
		if err != nil {
			if s.log != nil {
				s.log.Printf("httpapi: geoip refresh history: %v", err)
			}
			warning = "База применена, но не удалось обновить уже накопленные IP"
		} else {
			enriched = n
		}
	}

	s.audit(r, "settings.geoip", kind, dbType)
	resp := map[string]any{
		"ok":            true,
		"kind":          kind,
		"database_type": dbType,
		"enriched":      enriched,
		"settings":      s.geoStatus(),
	}
	if warning != "" {
		resp["warning"] = warning
	}
	writeJSON(w, http.StatusOK, resp)
}
