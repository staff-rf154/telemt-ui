package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

const mapPointsLimit = 5000

type mapPointDTO struct {
	ClientID    string    `json:"client_id"`
	Username    string    `json:"username"`
	IP          string    `json:"ip,omitempty"`
	IPHidden    bool      `json:"ip_hidden,omitempty"`
	CountryCode string    `json:"country_code,omitempty"`
	CountryName string    `json:"country_name,omitempty"`
	ASN         int64     `json:"asn,omitempty"`
	Operator    string    `json:"operator,omitempty"`
	Latitude    *float64  `json:"latitude"`
	Longitude   *float64  `json:"longitude"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Active      bool      `json:"active"`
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
		item := mapPointDTO{
			ClientID:    p.ClientID,
			Username:    p.Username,
			IP:          p.IP,
			CountryCode: p.CountryCode,
			CountryName: p.CountryName,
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
