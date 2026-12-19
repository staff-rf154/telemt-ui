package geo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsPrefersUploadedFiles(t *testing.T) {
	dir := t.TempDir()
	city := CityPath(dir)
	asn := ASNPath(dir)
	if err := os.WriteFile(city, []byte("city"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(asn, []byte("asn"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotCity, gotASN := ResolvePaths(dir, "/env/city.mmdb", "/env/asn.mmdb")
	if gotCity != city || gotASN != asn {
		t.Fatalf("paths = %q, %q", gotCity, gotASN)
	}
	emptyDir := t.TempDir()
	gotCity, gotASN = ResolvePaths(emptyDir, "/env/city.mmdb", "/env/asn.mmdb")
	if gotCity != "/env/city.mmdb" || gotASN != "/env/asn.mmdb" {
		t.Fatalf("fallback paths = %q, %q", gotCity, gotASN)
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
	r := New("", "", nil)
	defer r.Close()
	if r.Available() {
		t.Fatal("empty resolver must be unavailable")
	}
	if info := r.Lookup("192.168.1.1"); !info.Local || info.CountryCode != "local" {
		t.Fatalf("local info = %+v", info)
	}
	if err := r.Reload(bad, ""); err == nil {
		t.Fatal("expected reload error for invalid db")
	}
	if r.Available() {
		t.Fatal("resolver must remain unavailable after failed reload")
	}
	if err := r.Reload("", ""); err != nil {
		t.Fatalf("reload empty: %v", err)
	}
	if r.Available() {
		t.Fatal("resolver must remain unavailable with empty paths")
	}
}
