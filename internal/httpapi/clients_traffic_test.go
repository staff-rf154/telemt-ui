package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

func TestHandleListClientsTrafficTotals(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	ctx := context.Background()
	alice, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create alice: %v", err)
	}
	bob, err := srv.store.CreateClient(ctx, store.Client{Username: "bob", Enabled: true})
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}
	if err := srv.store.AddTrafficTotals(ctx, alice.ID, 100, 50); err != nil {
		t.Fatalf("alice totals: %v", err)
	}
	if err := srv.store.AddTrafficTotals(ctx, bob.ID, 10, 5); err != nil {
		t.Fatalf("bob totals: %v", err)
	}
	day := time.Now().Format("2006-01-02")
	if err := srv.store.AddTrafficDaily(ctx, day, alice.ID, 200, 100, 1); err != nil {
		t.Fatalf("alice daily: %v", err)
	}
	if err := srv.store.AddTrafficDaily(ctx, day, bob.ID, 50, 25, 1); err != nil {
		t.Fatalf("bob daily: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/clients?page=1&page_size=25", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleListClients(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Clients []struct {
			Username     string `json:"username"`
			TrafficToday int64  `json:"traffic_today"`
			TrafficTotal int64  `json:"traffic_total"`
		} `json:"clients"`
		TrafficTotal      int64 `json:"traffic_total"`
		TrafficTodayTotal int64 `json:"traffic_today_total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Clients) != 2 {
		t.Fatalf("clients count = %d, body = %s", len(resp.Clients), rec.Body.String())
	}
	byName := make(map[string]struct{ today, total int64 }, len(resp.Clients))
	for _, c := range resp.Clients {
		byName[c.Username] = struct{ today, total int64 }{c.TrafficToday, c.TrafficTotal}
	}
	if got := byName["alice"]; got.total != 150 || got.today != 300 {
		t.Fatalf("alice traffic = %+v", got)
	}
	if got := byName["bob"]; got.total != 15 || got.today != 75 {
		t.Fatalf("bob traffic = %+v", got)
	}
	if resp.TrafficTotal != 165 {
		t.Fatalf("traffic_total = %d, want 165", resp.TrafficTotal)
	}
	if resp.TrafficTodayTotal != 375 {
		t.Fatalf("traffic_today_total = %d, want 375", resp.TrafficTodayTotal)
	}
}
