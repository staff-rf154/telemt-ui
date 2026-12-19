package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	mapPointsLimit        = 5000
	nominatimReverseURL   = "https://nominatim.openstreetmap.org/reverse"
	reverseGeocodeTimeout = 5 * time.Second
)

type mapPointDTO struct {
	ClientID    string    `json:"client_id"`
	Username    string    `json:"username"`
	IP          string    `json:"ip,omitempty"`
	IPHidden    bool      `json:"ip_hidden,omitempty"`
	CountryCode string    `json:"country_code,omitempty"`
	CountryName string    `json:"country_name,omitempty"`
	City        string    `json:"city,omitempty"`
	ASN         int64     `json:"asn,omitempty"`
	Operator    string    `json:"operator,omitempty"`
	Latitude    *float64  `json:"latitude"`
	Longitude   *float64  `json:"longitude"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Active      bool      `json:"active"`
}

type reverseAddress struct {
	Address string `json:"address"`
	Street  string `json:"street,omitempty"`
	House   string `json:"house,omitempty"`
	City    string `json:"city,omitempty"`
	Country string `json:"country,omitempty"`
}

type mapClientDTO struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Points   int    `json:"points"`
}

type mapPointsResponse struct {
	Points    []mapPointDTO  `json:"points"`
	Clients   []mapClientDTO `json:"clients"`
	Total     int            `json:"total"`
	Truncated bool           `json:"truncated"`
	Days      int            `json:"days"`
	ClientID  string         `json:"client_id,omitempty"`
}

func (s *Server) handleMapPoints(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Хранилище недоступно")
		return
	}
	q := r.URL.Query()
	clientID := strings.TrimSpace(q.Get("client_id"))
	days := 30
	if raw := strings.TrimSpace(q.Get("days")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 3650 {
			writeFieldErr(w, http.StatusBadRequest, "Проверьте период", map[string]string{
				"days": "Период: целое число дней от 0 (всё время) до 3650",
			})
			return
		}
		days = n
	}
	var since time.Time
	if days > 0 {
		since = time.Now().UTC().AddDate(0, 0, -days)
	}

	points, total, err := s.store.ListMapPointsFiltered(r.Context(), clientID, since, mapPointsLimit)
	if err != nil {
		s.storeError(w, err, "Не удалось получить точки карты")
		return
	}
	clients, err := s.store.ListMapClients(r.Context(), since)
	if err != nil {
		s.storeError(w, err, "Не удалось получить список клиентов для карты")
		return
	}

	hideIP := userFrom(r.Context()).Role == "viewer" && !s.viewerShowIP(r)
	stats := s.activeStatsByUsername(r.Context())
	activeByUser := make(map[string]map[string]struct{}, len(stats))
	for username, st := range stats {
		if len(st.ActiveIPs) == 0 {
			continue
		}
		set := make(map[string]struct{}, len(st.ActiveIPs))
		for _, ip := range st.ActiveIPs {
			set[ip] = struct{}{}
		}
		activeByUser[username] = set
	}

	outPoints := make([]mapPointDTO, 0, len(points))
	for _, p := range points {
		active := false
		if set := activeByUser[p.Username]; set != nil {
			_, active = set[p.IP]
		}
		city := p.City
		if city == "" && s.geo != nil && p.IP != "" {
			city = s.geo.Lookup(p.IP).City
		}
		item := mapPointDTO{
			ClientID:    p.ClientID,
			Username:    p.Username,
			IP:          p.IP,
			CountryCode: p.CountryCode,
			CountryName: p.CountryName,
			City:        city,
			ASN:         p.ASN,
			Operator:    p.Operator,
			Latitude:    p.Latitude,
			Longitude:   p.Longitude,
			FirstSeen:   p.FirstSeen,
			LastSeen:    p.LastSeen,
			Active:      active,
		}
		if hideIP {
			item.IP = ""
			item.IPHidden = true
		}
		outPoints = append(outPoints, item)
	}
	outClients := make([]mapClientDTO, 0, len(clients))
	for _, c := range clients {
		outClients = append(outClients, mapClientDTO{ID: c.ID, Username: c.Username, Points: c.Points})
	}
	writeJSON(w, http.StatusOK, mapPointsResponse{
		Points:    outPoints,
		Clients:   outClients,
		Total:     total,
		Truncated: total > len(outPoints),
		Days:      days,
		ClientID:  clientID,
	})
}

func (s *Server) handleMapAddress(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lat, latErr := strconv.ParseFloat(strings.TrimSpace(q.Get("lat")), 64)
	lon, lonErr := strconv.ParseFloat(strings.TrimSpace(q.Get("lon")), 64)
	if latErr != nil || lonErr != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте координаты", map[string]string{
			"lat": "Широта: число от -90 до 90",
			"lon": "Долгота: число от -180 до 180",
		})
		return
	}
	addr, err := s.reverseGeocode(r.Context(), lat, lon)
	if err != nil {
		if s.log != nil {
			s.log.Printf("httpapi: обратное геокодирование %.4f,%.4f: %v", lat, lon, err)
		}
		writeErr(w, http.StatusBadGateway, "geocode_failed", "Не удалось определить адрес")
		return
	}
	writeJSON(w, http.StatusOK, addr)
}

func (s *Server) reverseGeocode(ctx context.Context, lat, lon float64) (reverseAddress, error) {
	key := fmt.Sprintf("%.4f,%.4f", lat, lon)
	s.reverseMu.Lock()
	if cached, ok := s.reverseCache[key]; ok {
		s.reverseMu.Unlock()
		return cached, nil
	}
	s.reverseMu.Unlock()

	base := strings.TrimSpace(s.reverseURL)
	if base == "" {
		base = nominatimReverseURL
	}
	params := url.Values{}
	params.Set("format", "jsonv2")
	params.Set("lat", strconv.FormatFloat(lat, 'f', 6, 64))
	params.Set("lon", strconv.FormatFloat(lon, 'f', 6, 64))
	params.Set("zoom", "18")
	params.Set("addressdetails", "1")
	params.Set("accept-language", "ru")

	reqCtx, cancel := context.WithTimeout(ctx, reverseGeocodeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"?"+params.Encode(), nil)
	if err != nil {
		return reverseAddress{}, err
	}
	req.Header.Set("User-Agent", "telemt-ui/1.0 (reverse geocoding)")
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return reverseAddress{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return reverseAddress{}, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	var payload struct {
		DisplayName string `json:"display_name"`
		Address     struct {
			Road         string `json:"road"`
			HouseNumber  string `json:"house_number"`
			City         string `json:"city"`
			Town         string `json:"town"`
			Village      string `json:"village"`
			Municipality string `json:"municipality"`
			Country      string `json:"country"`
		} `json:"address"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return reverseAddress{}, err
	}
	out := reverseAddress{
		Street:  strings.TrimSpace(payload.Address.Road),
		House:   strings.TrimSpace(payload.Address.HouseNumber),
		City:    firstNonEmpty(payload.Address.City, payload.Address.Town, payload.Address.Village, payload.Address.Municipality),
		Country: strings.TrimSpace(payload.Address.Country),
	}
	switch {
	case out.Street != "" && out.House != "":
		out.Address = out.Street + ", " + out.House
	case out.Street != "":
		out.Address = out.Street
	default:
		out.Address = strings.TrimSpace(payload.DisplayName)
	}

	s.reverseMu.Lock()
	if s.reverseCache == nil || len(s.reverseCache) >= 2000 {
		s.reverseCache = make(map[string]reverseAddress)
	}
	s.reverseCache[key] = out
	s.reverseMu.Unlock()
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
