package store

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestRefreshIPGeoUpdatesHistoryAndCache(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := s.CreateClient(ctx, Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	first := time.Unix(1_700_000_000, 0).UTC()
	last := first.Add(time.Hour)
	if _, err := s.InsertIPHistory(ctx, IPRecord{
		ClientID: client.ID, IP: "203.0.113.10", CountryCode: "DE", CountryName: "Германия",
		ASN: 64500, Operator: "Old", FirstSeen: first, LastSeen: last,
	}); err != nil {
		t.Fatalf("insert: %v", err)
	}
	lat, lon := 55.7, 37.6
	n, err := s.RefreshIPGeo(ctx, func(ip string) GeoInfo {
		if ip != "203.0.113.10" {
			return GeoInfo{}
		}
		return GeoInfo{
			CountryCode: "RU", CountryName: "Россия", City: "Москва",
			ASN: 64501, Operator: "New", Latitude: &lat, Longitude: &lon,
		}
	})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if n != 1 {
		t.Fatalf("enriched = %d, want 1", n)
	}
	items, err := s.ListIPHistory(ctx, client.ID, 10, 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("list history: %+v err=%v", items, err)
	}
	got := items[0]
	if got.CountryCode != "RU" || got.CountryName != "Россия" || got.City != "Москва" || got.ASN != 64501 || got.Operator != "New" {
		t.Fatalf("history not updated: %+v", got)
	}
	if got.Latitude == nil || got.Longitude == nil || *got.Latitude != lat || *got.Longitude != lon {
		t.Fatalf("coordinates not updated: %+v", got)
	}
	if !got.FirstSeen.Equal(first) || !got.LastSeen.Equal(last) {
		t.Fatalf("timestamps changed: first=%v last=%v", got.FirstSeen, got.LastSeen)
	}
	var (
		geo      GeoInfo
		latValue sql.NullFloat64
		lonValue sql.NullFloat64
	)
	if err := s.reader.QueryRowContext(ctx,
		`SELECT COALESCE(country_code, ''), COALESCE(country_name, ''), COALESCE(city, ''), COALESCE(asn, 0), COALESCE(operator, ''), latitude, longitude
		 FROM ip_geo WHERE ip = ?`, "203.0.113.10").
		Scan(&geo.CountryCode, &geo.CountryName, &geo.City, &geo.ASN, &geo.Operator, &latValue, &lonValue); err != nil {
		t.Fatalf("get ip geo: %v", err)
	}
	geo.Latitude = nullFloat64Ptr(latValue)
	geo.Longitude = nullFloat64Ptr(lonValue)
	if geo.CountryCode != "RU" || geo.City != "Москва" || geo.ASN != 64501 || geo.Latitude == nil || *geo.Latitude != lat {
		t.Fatalf("ip_geo not updated: %+v", geo)
	}
}
