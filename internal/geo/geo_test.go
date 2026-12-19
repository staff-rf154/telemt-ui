package geo

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolvePathsPrecedence(t *testing.T) {
	dir := t.TempDir()
	bundled := t.TempDir()
	autoDir := AutoDir(dir)
	manualCity, manualASN := CityPath(dir), ASNPath(dir)
	autoCity, autoV4, autoV6, autoASN := CityPath(autoDir), CityV4Path(autoDir), CityV6Path(autoDir), ASNPath(autoDir)
	bundledV4, bundledV6, bundledASN := CityV4Path(bundled), CityV6Path(bundled), ASNPath(bundled)
	writeTestFile(t, bundledV4)
	writeTestFile(t, bundledV6)
	writeTestFile(t, bundledASN)

	got := ResolvePaths(dir, "", "", bundled)
	if got.City != "" || got.CityV4 != bundledV4 || got.CityV6 != bundledV6 || got.ASN != bundledASN {
		t.Fatalf("bundled paths = %+v", got)
	}

	writeTestFile(t, autoCity)
	got = ResolvePaths(dir, "", "", bundled)
	if got.City != autoCity || got.CityV4 != "" || got.ASN != bundledASN {
		t.Fatalf("legacy auto paths = %+v", got)
	}

	writeTestFile(t, autoV4)
	writeTestFile(t, autoV6)
	writeTestFile(t, autoASN)
	got = ResolvePaths(dir, "", "", bundled)
	if got.City != "" || got.CityV4 != autoV4 || got.CityV6 != autoV6 || got.ASN != autoASN {
		t.Fatalf("auto split paths = %+v", got)
	}

	writeTestFile(t, manualCity)
	writeTestFile(t, manualASN)
	got = ResolvePaths(dir, "", "", bundled)
	if got.City != manualCity || got.CityV4 != "" || got.CityV6 != "" || got.ASN != manualASN {
		t.Fatalf("manual paths = %+v", got)
	}

	envDir := t.TempDir()
	envCity, envASN := filepath.Join(envDir, "city.mmdb"), filepath.Join(envDir, "asn.mmdb")
	writeTestFile(t, envCity)
	writeTestFile(t, envASN)
	emptyDir := t.TempDir()
	got = ResolvePaths(emptyDir, envCity, envASN, bundled)
	if got.City != envCity || got.CityV4 != "" || got.ASN != envASN {
		t.Fatalf("env paths = %+v", got)
	}

	legacyBundled := t.TempDir()
	writeTestFile(t, CityPath(legacyBundled))
	writeTestFile(t, ASNPath(legacyBundled))
	got = ResolvePaths(t.TempDir(), "", "", legacyBundled)
	if got.City != CityPath(legacyBundled) || got.CityV4 != "" || got.ASN != ASNPath(legacyBundled) {
		t.Fatalf("legacy bundled paths = %+v", got)
	}
}

func TestValidateRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.mmdb")
	if err := os.WriteFile(path, []byte("not a maxmind db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(path, "city"); err == nil {
		t.Fatal("expected validation error")
	}
	if _, err := Validate(path, "asn"); err == nil {
		t.Fatal("expected validation error for asn")
	}
	if _, err := Validate(path, "other"); err == nil {
		t.Fatal("expected validation error for kind")
	}
}

func TestResolverReloadKeepsOldOnErrorAndLocalLookup(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.mmdb")
	if err := os.WriteFile(bad, []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := New(Paths{}, nil)
	defer r.Close()
	if r.Available() {
		t.Fatal("empty resolver must be unavailable")
	}
	if info := r.Lookup("192.168.1.1"); !info.Local || info.CountryCode != "local" {
		t.Fatalf("local info = %+v", info)
	}
	if err := r.Reload(Paths{City: bad}); err == nil {
		t.Fatal("expected reload error for invalid db")
	}
	if r.Available() {
		t.Fatal("resolver must remain unavailable after failed reload")
	}
	if err := r.Reload(Paths{}); err != nil {
		t.Fatalf("reload empty: %v", err)
	}
	if r.Available() {
		t.Fatal("resolver must remain unavailable with empty paths")
	}
}

func TestResolverSplitSapicsLookupAndStatus(t *testing.T) {
	paths := Paths{
		CityV4: filepath.Join("testdata", "city-v4.mmdb"),
		CityV6: filepath.Join("testdata", "city-v6.mmdb"),
		ASN:    filepath.Join("testdata", "asn-flat.mmdb"),
	}
	r := New(paths, nil)
	defer r.Close()
	if !r.Available() {
		t.Fatal("split resolver must be available")
	}

	st := r.Status()
	if !st.City.Loaded || !st.ASN.Loaded || st.City.DatabaseType != "city ipv4+ipv6" {
		t.Fatalf("status = %+v", st)
	}
	if st.City.Size <= 0 {
		t.Fatalf("city size = %d", st.City.Size)
	}

	v4 := r.Lookup("1.1.1.1")
	if v4.CountryCode != "DE" || v4.City != "Berlin" || v4.ASN != 64500 || v4.Operator != "Test ASN" {
		t.Fatalf("v4 info = %+v", v4)
	}
	if v4.Latitude == nil || v4.Longitude == nil || math.Abs(*v4.Latitude-52.52) > 1e-4 || math.Abs(*v4.Longitude-13.405) > 1e-4 {
		t.Fatalf("v4 coords = %v, %v", v4.Latitude, v4.Longitude)
	}

	v6 := r.Lookup("2606:4700::1111")
	if v6.CountryCode != "DE" || v6.Latitude == nil || v6.Longitude == nil {
		t.Fatalf("v6 info = %+v", v6)
	}

	if err := r.Reload(Paths{City: filepath.Join("testdata", "city.mmdb")}); err != nil {
		t.Fatalf("reload combined: %v", err)
	}
	st = r.Status()
	if !st.City.Loaded || st.City.DatabaseType != "GeoLite2-City" {
		t.Fatalf("combined status = %+v", st.City)
	}
	combined := r.Lookup("203.0.113.10")
	if combined.CountryCode != "RU" || combined.CountryName != "Россия" || combined.Latitude == nil || *combined.Latitude != 55.75 {
		t.Fatalf("combined info = %+v", combined)
	}
}

func TestLocalNovosibirskSubnets(t *testing.T) {
	r := New(Paths{}, nil)
	defer r.Close()
	for _, ip := range []string{"10.54.0.1", "10.54.255.254", "172.54.1.1", "172.54.255.254"} {
		info := r.Lookup(ip)
		if !info.Local || info.CountryCode != "local" || info.CountryName != "Локальный" || info.City != "Новосибирск" {
			t.Fatalf("%s info = %+v", ip, info)
		}
		if info.Latitude == nil || info.Longitude == nil || math.Abs(*info.Latitude-55.0084) > 1e-4 || math.Abs(*info.Longitude-82.9357) > 1e-4 {
			t.Fatalf("%s coords = %v, %v", ip, info.Latitude, info.Longitude)
		}
	}
	if info := r.Lookup("10.55.0.1"); !info.Local || info.City != "" || info.Latitude != nil {
		t.Fatalf("other private info = %+v", info)
	}
	if info := r.Lookup("172.55.0.1"); info.Local || info.City != "" {
		t.Fatalf("other public info = %+v", info)
	}
}
