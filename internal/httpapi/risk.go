package httpapi

import (
	"net/http"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

func (s *Server) handleRiskEvents(w http.ResponseWriter, r *http.Request) {
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	if page < 1 {
		page = 1
	}
	size := parseIntDefault(r.URL.Query().Get("page_size"), 100)
	if size < 1 || size > 500 {
		size = 100
	}
	events, err := s.store.ListRiskEvents(r.Context(), size, (page-1)*size)
	if err != nil {
		s.storeError(w, err, "Не удалось получить события риска")
		return
	}
	hide := userFrom(r.Context()).Role == "viewer" && !s.viewerShowIP(r)
	out := make([]map[string]any, 0, len(events))
	for _, e := range events {
		item := map[string]any{
			"id": e.ID, "ts": e.TS, "client_id": e.ClientID, "severity": e.Severity,
			"reason": e.Reason, "country_code": e.CountryCode, "details": e.Details,
		}
		if !hide {
			item["ip"] = e.IP
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "page": page, "page_size": size})
}

func (s *Server) handleRiskThresholds(w http.ResponseWriter, r *http.Request) {
	thresholds, err := s.store.ListRiskThresholds(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить пороги")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thresholds": thresholds})
}

func (s *Server) handleSetRiskThresholds(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Thresholds map[string]float64 `json:"thresholds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	existing, err := s.store.ListRiskThresholds(r.Context())
	if err != nil {
		s.storeError(w, err, "Не удалось получить пороги")
		return
	}
	byID := make(map[string]store.RiskThreshold, len(existing))
	for _, t := range existing {
		byID[t.ID] = t
	}
	fields := map[string]string{}
	for id, val := range body.Thresholds {
		t, ok := byID[id]
		if !ok {
			fields[id] = "Неизвестный порог"
			continue
		}
		if val < 0 {
			fields[id] = "Значение не может быть отрицательным"
			continue
		}
		t.Value = val
		if err := s.store.SetRiskThreshold(r.Context(), t); err != nil {
			s.storeError(w, err, "Не удалось сохранить порог")
			return
		}
	}
	if len(fields) > 0 {
		writeFieldErr(w, http.StatusBadRequest, "Проверьте пороги", fields)
		return
	}
	s.audit(r, "risk.thresholds", "risk", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
