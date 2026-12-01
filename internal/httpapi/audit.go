package httpapi

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := parseIntDefault(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	size := parseIntDefault(q.Get("page_size"), 100)
	if size < 1 || size > 1000 {
		size = 100
	}
	f := store.AuditFilter{
		Action: q.Get("action"), Actor: q.Get("actor"), Target: q.Get("target"),
		Limit: size, Offset: (page - 1) * size,
	}
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.From = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.To = &t
		}
	}
	events, total, err := s.store.ListAudit(r.Context(), f)
	if err != nil {
		s.storeError(w, err, "Не удалось получить журнал")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events, "total": total, "page": page, "page_size": size,
	})
}

func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	events, _, err := s.store.ListAudit(r.Context(), store.AuditFilter{Limit: 10000})
	if err != nil {
		s.storeError(w, err, "Не удалось получить журнал")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="audit.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"time", "actor", "ip", "country", "action", "target", "details"})
	for _, e := range events {
		_ = cw.Write([]string{
			time.Unix(e.TS, 0).UTC().Format(time.RFC3339), e.ActorUsername, e.ActorIP,
			e.ActorCountry, e.Action, e.Target, e.Details,
		})
	}
	cw.Flush()
	s.audit(r, "audit.export", "csv", strconv.Itoa(len(events)))
}
