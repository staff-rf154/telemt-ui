package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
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
}

type geoStatusDTO struct {
	Available bool           `json:"available"`
	BuildTime *time.Time     `json:"build_time,omitempty"`
	City      geoDBStatusDTO `json:"city"`
	ASN       geoDBStatusDTO `json:"asn"`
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

func geoDBStatusDTOFrom(src geo.DBStatus) geoDBStatusDTO {
	out := geoDBStatusDTO{
		Loaded:       src.Loaded,
		Path:         src.Path,
		Size:         src.Size,
		DatabaseType: src.DatabaseType,
	}
	if !src.ModTime.IsZero() {
		t := src.ModTime.UTC()
		out.UpdatedAt = &t
	}
	return out
}

func (s *Server) geoStatus() geoStatusDTO {
	if s.geo == nil {
		return geoStatusDTO{}
	}
	st := s.geo.Status()
	out := geoStatusDTO{
		Available: st.Available,
		City:      geoDBStatusDTOFrom(st.City),
		ASN:       geoDBStatusDTOFrom(st.ASN),
	}
	if !st.BuildTime.IsZero() {
		t := st.BuildTime.UTC()
		out.BuildTime = &t
	}
	return out
}

func (s *Server) handleGetGeoIP(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.geoStatus())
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
	cityPath, asnPath := geo.ResolvePaths(dir, cityFallback, asnFallback)
	if err := s.geo.Reload(cityPath, asnPath); err != nil {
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
