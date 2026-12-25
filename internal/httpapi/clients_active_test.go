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

func TestActiveStatsMap(t *testing.T) {
	users := []telemtclient.User{
		{
			Username:           "alice",
			CurrentConnections: 4,
			ActiveUniqueIPs:    2,
			ActiveUniqueIPList: []string{"203.0.113.10", "203.0.113.11"},
		},
		{Username: "bob"},
	}

	stats := activeStatsMap(users)
	alice, ok := stats["alice"]
	if !ok {
		t.Fatal("alice missing")
	}
	if alice.CurrentConnections != 4 || alice.ActiveUniqueIPs != 2 || len(alice.ActiveIPs) != 2 {
		t.Fatalf("unexpected alice stats: %+v", alice)
	}
	bob, ok := stats["bob"]
	if !ok {
		t.Fatal("bob missing")
	}
	if bob.CurrentConnections != 0 || bob.ActiveUniqueIPs != 0 || len(bob.ActiveIPs) != 0 {
		t.Fatalf("unexpected bob stats: %+v", bob)
	}
}

func TestActiveIPSet(t *testing.T) {
	stats := map[string]activeClientStats{
		"alice": {ActiveIPs: []string{"203.0.113.10", "203.0.113.11"}},
		"bob":   {},
	}
	set := activeIPSet(stats, "alice")
	if _, ok := set["203.0.113.10"]; !ok {
		t.Fatalf("missing active ip: %v", set)
	}
	if len(set) != 2 {
		t.Fatalf("active set size = %d", len(set))
	}
	if got := activeIPSet(stats, "bob"); got != nil {
		t.Fatalf("bob active set = %v, want nil", got)
	}
	if got := activeIPSet(stats, "carol"); got != nil {
		t.Fatalf("carol active set = %v, want nil", got)
	}
	if got := activeIPSet(nil, "alice"); got != nil {
		t.Fatalf("nil stats active set = %v, want nil", got)
	}
}

func TestHandleClientIPsMarksActiveIPs(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	ctx := context.Background()
	client, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	for _, ip := range []string{"203.0.113.10", "203.0.113.11"} {
		if _, err := srv.store.InsertIPHistory(ctx, store.IPRecord{ClientID: client.ID, IP: ip}); err != nil {
			t.Fatalf("insert ip %s: %v", ip, err)
		}
	}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"username":"alice","active_unique_ips":1,"active_unique_ips_list":["203.0.113.10"]}]}`))
	}))
	defer fake.Close()
	srv.telemt = telemtclient.New(fake.URL, "token", time.Second)

	req := httptest.NewRequest(http.MethodGet, "/api/clients/"+client.ID+"/ips", nil)
	req.SetPathValue("id", client.ID)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleClientIPs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		IPs []struct {
			IP     string `json:"ip"`
			Active bool   `json:"active"`
		} `json:"ips"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.IPs) != 2 {
		t.Fatalf("ips count = %d", len(resp.IPs))
	}
	active := make(map[string]bool, len(resp.IPs))
	for _, item := range resp.IPs {
		active[item.IP] = item.Active
	}
	if !active["203.0.113.10"] {
		t.Fatalf("203.0.113.10 must be active: %+v", active)
	}
	if active["203.0.113.11"] {
		t.Fatalf("203.0.113.11 must not be active: %+v", active)
	}
}

func TestClientDTOActiveStatsVisibility(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	stats := map[string]activeClientStats{
		"alice": {
			CurrentConnections: 3,
			ActiveUniqueIPs:    2,
			ActiveIPs:          []string{"203.0.113.10", "203.0.113.11"},
		},
	}
	client := store.Client{ID: "c1", Username: "alice"}

	adminReq := httptest.NewRequest(http.MethodGet, "/api/clients/c1", nil)
	adminReq = adminReq.WithContext(context.WithValue(adminReq.Context(), ctxUser, store.User{Role: "admin"}))
	dto := srv.clientDTO(adminReq, client, stats)
	if dto.CurrentConnections == nil || *dto.CurrentConnections != 3 {
		t.Fatalf("current_connections = %v", dto.CurrentConnections)
	}
	if dto.ActiveUniqueIPs == nil || *dto.ActiveUniqueIPs != 2 {
		t.Fatalf("active_unique_ips = %v", dto.ActiveUniqueIPs)
	}
	if len(dto.ActiveIPs) != 2 {
		t.Fatalf("active_ips = %v", dto.ActiveIPs)
	}

	viewerReq := httptest.NewRequest(http.MethodGet, "/api/clients/c1", nil)
	viewerReq = viewerReq.WithContext(context.WithValue(viewerReq.Context(), ctxUser, store.User{Role: "viewer"}))
	dto = srv.clientDTO(viewerReq, client, stats)
	if dto.ActiveIPs != nil {
		t.Fatalf("viewer must not receive active_ips: %v", dto.ActiveIPs)
	}
	if dto.CurrentConnections == nil || *dto.CurrentConnections != 3 {
		t.Fatalf("viewer current_connections = %v", dto.CurrentConnections)
	}

	dto = srv.clientDTO(adminReq, client, nil)
	if dto.CurrentConnections != nil || dto.ActiveUniqueIPs != nil {
		t.Fatalf("unavailable stats must be null: %+v", dto)
	}
}

func TestHandleClientIPsReturnsSeparateConnections(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	ctx := context.Background()
	client, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	old := time.Now().UTC().Add(-time.Hour)
	fresh := time.Now().UTC()
	if _, err := srv.store.InsertIPHistory(ctx, store.IPRecord{ClientID: client.ID, IP: "203.0.113.10", FirstSeen: old, LastSeen: old}); err != nil {
		t.Fatalf("insert old: %v", err)
	}
	if _, err := srv.store.InsertIPHistory(ctx, store.IPRecord{ClientID: client.ID, IP: "203.0.113.10", FirstSeen: fresh, LastSeen: fresh}); err != nil {
		t.Fatalf("insert fresh: %v", err)
	}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"username":"alice","active_unique_ips":1,"active_unique_ips_list":["203.0.113.10"]}]}`))
	}))
	defer fake.Close()
	srv.telemt = telemtclient.New(fake.URL, "token", time.Second)

	req := httptest.NewRequest(http.MethodGet, "/api/clients/"+client.ID+"/ips", nil)
	req.SetPathValue("id", client.ID)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleClientIPs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		IPs []struct {
			ID     int64  `json:"id"`
			IP     string `json:"ip"`
			Active bool   `json:"active"`
		} `json:"ips"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.IPs) != 2 {
		t.Fatalf("ips count = %d, want 2", len(resp.IPs))
	}
	if !resp.IPs[0].Active || resp.IPs[1].Active {
		t.Fatalf("only latest row must be active: %+v", resp.IPs)
	}
	if resp.IPs[0].ID == 0 || resp.IPs[0].ID == resp.IPs[1].ID {
		t.Fatalf("ids must be unique: %+v", resp.IPs)
	}
}
