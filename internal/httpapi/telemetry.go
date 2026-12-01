package httpapi

import (
	"net/http"
	"sort"
	"time"
)

func (s *Server) handleTelemetrySummary(w http.ResponseWriter, r *http.Request) {
	total, enabled, err := s.store.CountClients(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить клиентов")
		return
	}
	countries, _ := s.store.ListIPCountries(r.Context())
	totals, _ := s.store.ListTrafficTotals(r.Context())
	newCountries, _ := s.store.CountNewCountries(r.Context(), time.Now().UTC().Add(-24*time.Hour))
	riskTotal, _ := s.store.CountRiskEvents(r.Context())
	var bytesIn, bytesOut int64
	foreign := 0
	for _, t := range totals {
		bytesIn += t.BytesIn
		bytesOut += t.BytesOut
	}
	for _, c := range countries {
		if c.CountryCode != "" && c.CountryCode != "local" {
			foreign += int(c.Count)
		}
	}
	out := map[string]any{
		"clients_total": total, "clients_enabled": enabled,
		"countries": len(countries), "foreign_clients": foreign,
		"new_countries_24h": newCountries, "risk_events": riskTotal,
		"traffic_in": bytesIn, "traffic_out": bytesOut, "traffic_total": bytesIn + bytesOut,
		"telemt": s.telemtStatus(r.Context()),
	}
	if s.collector != nil {
		out["collector"] = s.collector.Status()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTelemetryCountries(w http.ResponseWriter, r *http.Request) {
	countries, err := s.store.ListIPCountries(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить страны")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"countries": countries})
}

func (s *Server) handleTelemetryTimeseries(w http.ResponseWriter, r *http.Request) {
	days := parseIntDefault(r.URL.Query().Get("days"), 30)
	if days < 1 || days > 365 {
		days = 30
	}
	daily, err := s.store.ListTrafficDaily(r.Context(), days)
	if err != nil {
		s.storeError(w, err, "Не удалось получить динамику")
		return
	}
	type point struct {
		Day         string `json:"day"`
		BytesIn     int64  `json:"bytes_in"`
		BytesOut    int64  `json:"bytes_out"`
		Connections int64  `json:"connections"`
	}
	byDay := make(map[string]*point)
	for _, d := range daily {
		p := byDay[d.Day]
		if p == nil {
			p = &point{Day: d.Day}
			byDay[d.Day] = p
		}
		p.BytesIn += d.BytesIn
		p.BytesOut += d.BytesOut
		p.Connections += d.Connections
	}
	out := make([]point, 0, len(byDay))
	for _, p := range byDay {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	writeJSON(w, http.StatusOK, map[string]any{"series": out})
}

func (s *Server) handleTelemetryMap(w http.ResponseWriter, r *http.Request) {
	points, err := s.store.ListMapPoints(r.Context(), 5000)
	if err != nil {
		s.storeError(w, err, "Не удалось получить точки карты")
		return
	}
	hide := userFrom(r.Context()).Role == "viewer" && !s.viewerShowIP(r)
	out := make([]map[string]any, 0, len(points))
	for _, p := range points {
		item := map[string]any{
			"client_id": p.ClientID, "username": p.Username,
			"country_code": p.CountryCode, "country_name": p.CountryName,
			"operator": p.Operator, "latitude": p.Latitude, "longitude": p.Longitude,
			"last_seen": p.LastSeen,
		}
		if !hide {
			item["ip"] = p.IP
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": out})
}

func (s *Server) handleCollectorStatus(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	if s.collector != nil {
		out["collector"] = s.collector.Status()
	}
	if v, err := s.store.GetSetting(r.Context(), "collector.last_success_at"); err == nil {
		out["last_success_at"] = v
	}
	if v, err := s.store.GetSetting(r.Context(), "collector.last_error"); err == nil && v != "" {
		out["last_error"] = v
	}
	if v, err := s.store.GetSetting(r.Context(), "collector.summary_json"); err == nil {
		out["summary"] = decodeJSONValue(v)
	}
	if s.geo != nil {
		out["geo_available"] = s.geo.Available()
		out["geo_build_time"] = s.geo.BuildTime()
	}
	writeJSON(w, http.StatusOK, out)
}
