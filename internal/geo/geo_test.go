package geo

import (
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
	autoCity, autoASN := CityPath(autoDir), ASNPath(autoDir)
	bundledCity, bundledASN := CityPath(bundled), ASNPath(bundled)
	writeTestFile(t, bundledCity)
	writeTestFile(t, bundledASN)

	gotCity, gotASN := ResolvePaths(dir, "", "", bundled)
	if gotCity != bundledCity || gotASN != bundledASN {
		t.Fatalf("bundled paths = %q, %q", gotCity, gotASN)
	}

	writeTestFile(t, autoCity)
	writeTestFile(t, autoASN)
	gotCity, gotASN = ResolvePaths(dir, "", "", bundled)
	if gotCity != autoCity || gotASN != autoASN {
		t.Fatalf("auto paths = %q, %q", gotCity, gotASN)
	}

	writeTestFile(t, manualCity)
	writeTestFile(t, manualASN)
	gotCity, gotASN = ResolvePaths(dir, "", "", bundled)
	if gotCity != manualCity || gotASN != manualASN {
		t.Fatalf("manual paths = %q, %q", gotCity, gotASN)
	}

	envDir := t.TempDir()
	envCity, envASN := filepath.Join(envDir, "city.mmdb"), filepath.Join(envDir, "asn.mmdb")
	writeTestFile(t, envCity)
	writeTestFile(t, envASN)
	emptyDir := t.TempDir()
	gotCity, gotASN = ResolvePaths(emptyDir, envCity, envASN, bundled)
	if gotCity != envCity || gotASN != envASN {
		t.Fatalf("env paths = %q, %q", gotCity, gotASN)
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
