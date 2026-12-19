package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/config"
	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

func geoUploadRequest(t *testing.T, kind string, filename string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if kind != "" {
		if err := mw.WriteField("kind", kind); err != nil {
			t.Fatal(err)
		}
	}
	if filename != "" {
		part, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/settings/geoip/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
}

func TestHandleGetGeoIPStatus(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	srv.cfg = &config.Config{GeoIPDir: t.TempDir()}
	srv.geo = geo.New(geo.Paths{}, nil)
	defer srv.geo.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/settings/geoip", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "viewer"}))
	rec := httptest.NewRecorder()
	srv.handleGetGeoIP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp geoStatusDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Available || resp.City.Loaded || resp.ASN.Loaded {
		t.Fatalf("unexpected status: %+v", resp)
	}
}

func TestHandleUploadGeoIPRejectsInvalidInputs(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	dir := t.TempDir()
	srv.cfg = &config.Config{GeoIPDir: dir}
	srv.geo = geo.New(geo.Paths{}, nil)
	defer srv.geo.Close()

	cases := []struct {
		name string
		req  *http.Request
		want string
	}{
		{name: "bad kind", req: geoUploadRequest(t, "country", "x.mmdb", []byte("abc")), want: "kind"},
		{name: "no file", req: geoUploadRequest(t, "city", "", nil), want: "file"},
		{name: "empty file", req: geoUploadRequest(t, "city", "x.mmdb", nil), want: "file"},
		{name: "invalid mmdb", req: geoUploadRequest(t, "city", "x.mmdb", []byte("not mmdb")), want: "file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.handleUploadGeoIP(rec, tc.req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var payload struct {
				Fields map[string]string `json:"fields"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if payload.Fields[tc.want] == "" {
				t.Fatalf("missing field %q in %s", tc.want, rec.Body.String())
			}
		})
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".geoip-") || strings.HasSuffix(entry.Name(), ".mmdb") {
			t.Fatalf("temporary/target file left behind: %s", entry.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "GeoLite2-City.mmdb")); err == nil {
		t.Fatal("invalid upload must not replace target")
	}
}

func TestHandleUploadGeoIPAppliesAndEnriches(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	dir := t.TempDir()
	srv.cfg = &config.Config{GeoIPDir: dir}
	srv.geo = geo.New(geo.Paths{}, nil)
	defer srv.geo.Close()

	ctx := context.Background()
	client, err := srv.store.CreateClient(ctx, store.Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	now := time.Now().UTC()
	if err := srv.store.UpsertIPHistory(ctx, store.IPRecord{
		ClientID: client.ID, IP: "203.0.113.10", FirstSeen: now, LastSeen: now,
	}); err != nil {
		t.Fatalf("upsert history: %v", err)
	}

	for _, tc := range []struct {
		kind, fixture, dbType string
	}{
		{kind: "city", fixture: "city.mmdb", dbType: "GeoLite2-City"},
		{kind: "asn", fixture: "asn.mmdb", dbType: "GeoLite2-ASN"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("testdata", tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.handleUploadGeoIP(rec, geoUploadRequest(t, tc.kind, tc.fixture, content))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var resp struct {
				OK           bool         `json:"ok"`
				Kind         string       `json:"kind"`
				DatabaseType string       `json:"database_type"`
				Enriched     int          `json:"enriched"`
				Settings     geoStatusDTO `json:"settings"`
				Warning      string       `json:"warning"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !resp.OK || resp.Kind != tc.kind || resp.DatabaseType != tc.dbType || resp.Enriched != 1 {
				t.Fatalf("unexpected upload response: %+v", resp)
			}
			if resp.Warning != "" {
				t.Fatalf("unexpected warning: %s", resp.Warning)
			}
			if tc.kind == "city" && !resp.Settings.City.Loaded {
				t.Fatalf("city not loaded: %+v", resp.Settings)
			}
			if tc.kind == "asn" && !resp.Settings.ASN.Loaded {
				t.Fatalf("asn not loaded: %+v", resp.Settings)
			}
		})
	}

	for _, name := range []string{"GeoLite2-City.mmdb", "GeoLite2-ASN.mmdb"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() == 0 {
			t.Fatalf("target file %s missing: info=%v err=%v", name, info, err)
		}
	}

	mapReq := httptest.NewRequest(http.MethodGet, "/api/map/points?client_id="+client.ID+"&days=7", nil)
	mapReq = mapReq.WithContext(context.WithValue(mapReq.Context(), ctxUser, store.User{Role: "admin"}))
	mapRec := httptest.NewRecorder()
	srv.handleMapPoints(mapRec, mapReq)
	if mapRec.Code != http.StatusOK {
		t.Fatalf("map status = %d, body = %s", mapRec.Code, mapRec.Body.String())
	}
	var mapResp mapPointsResponse
	if err := json.Unmarshal(mapRec.Body.Bytes(), &mapResp); err != nil {
		t.Fatalf("decode map: %v", err)
	}
	if len(mapResp.Points) != 1 {
		t.Fatalf("points = %+v", mapResp.Points)
	}
	point := mapResp.Points[0]
	if point.CountryCode != "RU" || point.CountryName != "Россия" || point.ASN != 64501 || point.Operator != "Test Operator" {
		t.Fatalf("history not enriched: %+v", point)
	}
	if point.Latitude == nil || point.Longitude == nil || *point.Latitude != 55.75 || *point.Longitude != 37.62 {
		t.Fatalf("coordinates missing: %+v", point)
	}
}

func TestHandleGetGeoIPStatusReportsSourceAndUpdater(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	dir := t.TempDir()
	bundled := t.TempDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bundled, 0o750); err != nil {
		t.Fatal(err)
	}
	city, err := os.ReadFile(filepath.Join("testdata", "city.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	asn, err := os.ReadFile(filepath.Join("testdata", "asn.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(geo.CityV4Path(bundled), city, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(geo.CityV6Path(bundled), city, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(geo.ASNPath(dir), asn, 0o644); err != nil {
		t.Fatal(err)
	}
	srv.cfg = &config.Config{GeoIPDir: dir, GeoIPBundledDir: bundled}
	paths := geo.ResolvePaths(dir, "", "", bundled)
	srv.geo = geo.New(paths, nil)
	defer srv.geo.Close()
	srv.geoUpdater = geo.NewUpdater("https://example.invalid/geolite", "", geo.AutoDir(dir), 24*time.Hour, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/settings/geoip", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUser, store.User{Role: "admin"}))
	rec := httptest.NewRecorder()
	srv.handleGetGeoIP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp geoStatusDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.City.Source != "bundled" || resp.ASN.Source != "uploaded" {
		t.Fatalf("sources = city:%q asn:%q", resp.City.Source, resp.ASN.Source)
	}
	if resp.Update == nil || !resp.Update.Enabled || resp.Update.IntervalSeconds != 86400 {
		t.Fatalf("update status = %+v", resp.Update)
	}
}
