package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

func listClientUsernames(t *testing.T, srv *Server, query string) ([]string, int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/clients?"+query, nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleListClients(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Clients []struct {
			Username string `json:"username"`
		} `json:"clients"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	names := make([]string, 0, len(resp.Clients))
	for _, c := range resp.Clients {
		names = append(names, c.Username)
	}
	return names, resp.Total
}

func assertUsernames(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("usernames = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("usernames = %v, want %v", got, want)
		}
	}
}

func TestHandleListClientsSortSQL(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	ctx := context.Background()
	day := time.Now().Format("2006-01-02")
	now := time.Now().UTC()

	type seed struct {
		name    string
		enabled bool
		quota   int64
		total   [2]int64
		today   [2]int64
		ips     int
		age     time.Duration
	}
	seeds := []seed{
		{name: "alice", enabled: true, quota: 200, total: [2]int64{100, 50}, today: [2]int64{400, 100}, ips: 2, age: time.Hour},
		{name: "bob", enabled: false, quota: 100, total: [2]int64{10, 5}, today: [2]int64{50, 25}, ips: 1, age: 3 * time.Hour},
		{name: "carol", enabled: true, quota: 300, total: [2]int64{200, 100}, today: [2]int64{150, 50}, ips: 3, age: 2 * time.Hour},
	}
	for _, s := range seeds {
		c, err := srv.store.CreateClient(ctx, store.Client{Username: s.name, Enabled: s.enabled})
		if err != nil {
			t.Fatalf("create %s: %v", s.name, err)
		}
		if err := srv.store.SetClientQuotaState(ctx, c.ID, s.quota, nil); err != nil {
			t.Fatalf("quota %s: %v", s.name, err)
		}
		if err := srv.store.AddTrafficTotals(ctx, c.ID, s.total[0], s.total[1]); err != nil {
			t.Fatalf("totals %s: %v", s.name, err)
		}
		if err := srv.store.AddTrafficDaily(ctx, day, c.ID, s.today[0], s.today[1], 1); err != nil {
			t.Fatalf("daily %s: %v", s.name, err)
		}
		for i := 0; i < s.ips; i++ {
			ip := s.name + "-" + string(rune('a'+i))
			if _, err := srv.store.InsertIPHistory(ctx, store.IPRecord{ClientID: c.ID, IP: ip, LastSeen: now.Add(-s.age)}); err != nil {
				t.Fatalf("ip %s: %v", s.name, err)
			}
		}
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"sort=username&order=asc", []string{"alice", "bob", "carol"}},
		{"sort=username&order=desc", []string{"carol", "bob", "alice"}},
		{"sort=enabled&order=desc", []string{"alice", "carol", "bob"}},
		{"sort=traffic_today&order=desc", []string{"alice", "carol", "bob"}},
		{"sort=traffic_total&order=desc", []string{"carol", "alice", "bob"}},
		{"sort=unique_ips&order=desc", []string{"carol", "alice", "bob"}},
		{"sort=quota&order=desc", []string{"carol", "alice", "bob"}},
		{"sort=last_seen&order=desc", []string{"alice", "carol", "bob"}},
	}
	for _, tc := range cases {
		got, total := listClientUsernames(t, srv, tc.query+"&page=1&page_size=25")
		if total != 3 {
			t.Fatalf("%s: total = %d, want 3", tc.query, total)
		}
		assertUsernames(t, got, tc.want...)
	}
}

func TestHandleListClientsSortLive(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	ctx := context.Background()
	for _, name := range []string{"alice", "bob", "carol"} {
		if _, err := srv.store.CreateClient(ctx, store.Client{Username: name, Enabled: true}); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":[
			{"username":"alice","active_unique_ips":1,"current_connections":5},
			{"username":"bob","active_unique_ips":3,"current_connections":1},
			{"username":"carol","active_unique_ips":2,"current_connections":3}
		]}`))
	}))
	defer fake.Close()
	srv.telemt = telemtclient.New(fake.URL, "token", time.Second)

	got, total := listClientUsernames(t, srv, "sort=active_unique_ips&order=desc&page=1&page_size=25")
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	assertUsernames(t, got, "bob", "carol", "alice")

	got, _ = listClientUsernames(t, srv, "sort=current_connections&order=asc&page=1&page_size=25")
	assertUsernames(t, got, "bob", "carol", "alice")

	got, total = listClientUsernames(t, srv, "sort=current_connections&order=desc&page=1&page_size=2")
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	assertUsernames(t, got, "alice", "carol")

	got, _ = listClientUsernames(t, srv, "sort=current_connections&order=desc&page=2&page_size=2")
	assertUsernames(t, got, "bob")
}
