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

func ptrFloat(v float64) *float64 { return &v }

func TestHandleMapPointsFilterOrderAndActive(t *testing.T) {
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
	now := time.Now().UTC()
	first := now.Add(-48 * time.Hour)
	second := now.Add(-24 * time.Hour)
	old := now.Add(-40 * 24 * time.Hour)
	records := []store.IPRecord{
		{ClientID: alice.ID, IP: "203.0.113.20", CountryCode: "DE", CountryName: "Германия", City: "Берлин", ASN: 64500, Operator: "Second", Latitude: ptrFloat(52.5), Longitude: ptrFloat(13.4), FirstSeen: second, LastSeen: second},
		{ClientID: alice.ID, IP: "203.0.113.10", CountryCode: "RU", CountryName: "Россия", ASN: 64501, Operator: "First", Latitude: ptrFloat(55.7), Longitude: ptrFloat(37.6), FirstSeen: first, LastSeen: now},
		{ClientID: alice.ID, IP: "203.0.113.30", CountryCode: "FR", CountryName: "Франция", Latitude: ptrFloat(48.8), Longitude: ptrFloat(2.3), FirstSeen: old, LastSeen: old},
		{ClientID: bob.ID, IP: "198.51.100.1", CountryCode: "US", CountryName: "США", Latitude: ptrFloat(40.7), Longitude: ptrFloat(-74.0), FirstSeen: first, LastSeen: second},
		{ClientID: alice.ID, IP: "203.0.113.99", CountryCode: "RU", FirstSeen: first, LastSeen: first},
	}
	for _, rec := range records {
		if _, err := srv.store.InsertIPHistory(ctx, rec); err != nil {
			t.Fatalf("insert %s: %v", rec.IP, err)
		}
	}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"username":"alice","active_unique_ips":1,"active_unique_ips_list":["203.0.113.10"]}]}`))
	}))
	defer fake.Close()
	srv.telemt = telemtclient.New(fake.URL, "token", time.Second)

	req := httptest.NewRequest(http.MethodGet, "/api/map/points?client_id="+alice.ID+"&days=7", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleMapPoints(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp mapPointsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Total != 2 || len(resp.Points) != 2 || resp.Truncated {
		t.Fatalf("unexpected total/points: %+v", resp)
	}
	if resp.Points[0].IP != "203.0.113.10" || resp.Points[1].IP != "203.0.113.20" {
		t.Fatalf("points not ordered by first_seen: %+v", resp.Points)
	}
	if !resp.Points[0].Active || resp.Points[1].Active {
		t.Fatalf("active flags: %+v", resp.Points)
	}
	if resp.Points[0].ASN != 64501 || resp.Points[0].Operator != "First" {
		t.Fatalf("asn/operator missing: %+v", resp.Points[0])
	}
	if resp.Points[1].City != "Берлин" {
		t.Fatalf("city missing: %+v", resp.Points[1])
	}
	if resp.Days != 7 || resp.ClientID != alice.ID {
		t.Fatalf("meta mismatch: %+v", resp)
	}
	if len(resp.Clients) != 2 {
		t.Fatalf("clients = %+v", resp.Clients)
	}
	for _, c := range resp.Clients {
		if c.ID == alice.ID && c.Points != 2 {
			t.Fatalf("alice points in period = %d, want 2", c.Points)
		}
	}

	allReq := httptest.NewRequest(http.MethodGet, "/api/map/points?days=0", nil)
	allReq = allReq.WithContext(context.WithValue(allReq.Context(), ctxUser, store.User{Role: "admin"}))
	allRec := httptest.NewRecorder()
	srv.handleMapPoints(allRec, allReq)
	if allRec.Code != http.StatusOK {
		t.Fatalf("all status = %d, body = %s", allRec.Code, allRec.Body.String())
	}
	var allResp mapPointsResponse
	if err := json.Unmarshal(allRec.Body.Bytes(), &allResp); err != nil {
		t.Fatalf("decode all: %v", err)
	}
	if allResp.Total != 2 || len(allResp.Points) != 2 {
		t.Fatalf("latest points: total=%d len=%d", allResp.Total, len(allResp.Points))
	}
	if allResp.Points[0].IP != "203.0.113.10" || allResp.Points[1].IP != "198.51.100.1" {
		t.Fatalf("latest per client not selected: %+v", allResp.Points)
	}
}

func TestHandleMapPointsWithoutClientReturnsLatestPerClientInPeriod(t *testing.T) {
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
	carol, err := srv.store.CreateClient(ctx, store.Client{Username: "carol", Enabled: true})
	if err != nil {
		t.Fatalf("create carol: %v", err)
	}
	now := time.Now().UTC()
	old := now.Add(-30 * 24 * time.Hour)
	records := []store.IPRecord{
		{ClientID: alice.ID, IP: "203.0.113.11", Latitude: ptrFloat(55.7), Longitude: ptrFloat(37.6), FirstSeen: now.Add(-48 * time.Hour), LastSeen: now.Add(-48 * time.Hour)},
		{ClientID: alice.ID, IP: "203.0.113.12", Latitude: ptrFloat(52.5), Longitude: ptrFloat(13.4), FirstSeen: now.Add(-72 * time.Hour), LastSeen: now.Add(-time.Hour)},
		{ClientID: bob.ID, IP: "198.51.100.2", Latitude: ptrFloat(40.7), Longitude: ptrFloat(-74.0), FirstSeen: now.Add(-24 * time.Hour), LastSeen: now.Add(-24 * time.Hour)},
		{ClientID: carol.ID, IP: "192.0.2.3", Latitude: ptrFloat(48.8), Longitude: ptrFloat(2.3), FirstSeen: old, LastSeen: old},
	}
	for _, rec := range records {
		if _, err := srv.store.InsertIPHistory(ctx, rec); err != nil {
			t.Fatalf("insert %s: %v", rec.IP, err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/map/points?days=7", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleMapPoints(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp mapPointsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Total != 2 || len(resp.Points) != 2 {
		t.Fatalf("points: total=%d len=%d %+v", resp.Total, len(resp.Points), resp.Points)
	}
	if resp.Points[0].IP != "203.0.113.12" || resp.Points[1].IP != "198.51.100.2" {
		t.Fatalf("unexpected latest points order: %+v", resp.Points)
	}
	for _, p := range resp.Points {
		if p.ClientID == carol.ID {
			t.Fatalf("old point outside period must be excluded: %+v", p)
		}
	}
}

func TestHandleMapPointsViewerHidesIP(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	ctx := context.Background()

	client, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	if _, err := srv.store.InsertIPHistory(ctx, store.IPRecord{
		ClientID: client.ID, IP: "203.0.113.10", CountryCode: "RU",
		Latitude: ptrFloat(55.7), Longitude: ptrFloat(37.6),
	}); err != nil {
		t.Fatalf("insert: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/map/points", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "viewer"}))
	rec := httptest.NewRecorder()
	srv.handleMapPoints(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp mapPointsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Points) != 1 {
		t.Fatalf("points = %+v", resp.Points)
	}
	if resp.Points[0].IP != "" || !resp.Points[0].IPHidden {
		t.Fatalf("viewer must not receive IP: %+v", resp.Points[0])
	}
}

func TestHandleMapPointsInvalidDays(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	req := httptest.NewRequest(http.MethodGet, "/api/map/points?days=-1", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleMapPoints(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandleMapAddressReverseGeocodeAndCache(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()

	calls := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("lat") == "" || r.URL.Query().Get("lon") == "" {
			t.Errorf("missing coordinates: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"display_name":"Новосибирск, Красный проспект, 1","address":{"road":"Красный проспект","house_number":"1","city":"Новосибирск","country":"Россия"}}`))
	}))
	defer fake.Close()
	srv.reverseURL = fake.URL

	req := httptest.NewRequest(http.MethodGet, "/api/map/address?lat=55.0084&lon=82.9357", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleMapAddress(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var addr reverseAddress
	if err := json.Unmarshal(rec.Body.Bytes(), &addr); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if addr.Address != "Красный проспект, 1" || addr.Street != "Красный проспект" || addr.House != "1" || addr.City != "Новосибирск" || addr.Country != "Россия" {
		t.Fatalf("unexpected address: %+v", addr)
	}

	repeat := httptest.NewRecorder()
	srv.handleMapAddress(repeat, req)
	if repeat.Code != http.StatusOK {
		t.Fatalf("repeat status = %d", repeat.Code)
	}
	if calls != 1 {
		t.Fatalf("upstream calls = %d, want cached 1", calls)
	}

	bad := httptest.NewRequest(http.MethodGet, "/api/map/address?lat=200&lon=82", nil)
	bad = bad.WithContext(context.WithValue(bad.Context(), ctxUser, store.User{Role: "admin"}))
	badRec := httptest.NewRecorder()
	srv.handleMapAddress(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad coords status = %d, body = %s", badRec.Code, badRec.Body.String())
	}
}

func TestClientActivityPeriod(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	ctx := context.Background()

	client, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	first := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	last := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	for _, rec := range []store.IPRecord{
		{ClientID: client.ID, IP: "203.0.113.1", FirstSeen: last, LastSeen: last},
		{ClientID: client.ID, IP: "203.0.113.2", FirstSeen: first, LastSeen: first},
	} {
		if _, err := srv.store.InsertIPHistory(ctx, rec); err != nil {
			t.Fatalf("insert %s: %v", rec.IP, err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/clients/"+client.ID, nil)
	req.SetPathValue("id", client.ID)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleGetClient(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var dto clientDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.FirstSeenAt == nil || !dto.FirstSeenAt.Equal(first) {
		t.Fatalf("first_seen_at = %v, want %v", dto.FirstSeenAt, first)
	}
	if dto.LastSeenAt == nil || !dto.LastSeenAt.Equal(last) {
		t.Fatalf("last_seen_at = %v, want %v", dto.LastSeenAt, last)
	}
}
