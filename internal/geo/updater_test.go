package geo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestUpdaterDownloadsAppliesAndSkipsUnchanged(t *testing.T) {
	city, err := os.ReadFile(filepath.Join("testdata", "city.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	asn, err := os.ReadFile(filepath.Join("testdata", "asn.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	downloads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var content []byte
		var etag string
		switch filepath.Base(r.URL.Path) {
		case cityFilename:
			content, etag = city, `"city-v1"`
		case asnFilename:
			content, etag = asn, `"asn-v1"`
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		if r.Method == http.MethodHead {
			return
		}
		mu.Lock()
		downloads++
		mu.Unlock()
		_, _ = w.Write(content)
	}))
	defer server.Close()

	dest := t.TempDir()
	reloads := 0
	u := NewUpdater(server.URL, "", dest, 24*time.Hour, nil, func(_, _ string) error {
		reloads++
		return nil
	})
	if err := u.Check(context.Background()); err != nil {
		t.Fatalf("check: %v", err)
	}
	if downloads != 2 || reloads != 1 {
		t.Fatalf("downloads=%d reloads=%d", downloads, reloads)
	}
	for _, name := range []string{cityFilename, asnFilename} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	st := u.Status()
	if !st.Enabled || st.LastError != "" || st.CityVersion == "" || st.ASNVersion == "" {
		t.Fatalf("status = %+v", st)
	}
	if err := u.Check(context.Background()); err != nil {
		t.Fatalf("second check: %v", err)
	}
	if downloads != 2 || reloads != 1 {
		t.Fatalf("unchanged check downloaded again: downloads=%d reloads=%d", downloads, reloads)
	}
}

func TestUpdaterFallsBackAndKeepsOldOnInvalidDownload(t *testing.T) {
	city, err := os.ReadFile(filepath.Join("testdata", "city.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	asn, err := os.ReadFile(filepath.Join("testdata", "asn.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	version := "v1"
	valid := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var content []byte
		switch filepath.Base(r.URL.Path) {
		case cityFilename:
			content = city
		case asnFilename:
			content = asn
		default:
			http.NotFound(w, r)
			return
		}
		if !valid {
			content = []byte("not mmdb")
		}
		w.Header().Set("ETag", `"`+version+`-`+filepath.Base(r.URL.Path)+`"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(content)
	}))
	defer server.Close()

	dest := t.TempDir()
	reloads := 0
	u := NewUpdater("http://127.0.0.1:1", server.URL, dest, 24*time.Hour, nil, func(_, _ string) error {
		reloads++
		return nil
	})
	if err := u.Check(context.Background()); err != nil {
		t.Fatalf("fallback check: %v", err)
	}
	if reloads != 1 {
		t.Fatalf("reloads = %d", reloads)
	}
	oldCity, err := os.ReadFile(CityPath(dest))
	if err != nil {
		t.Fatal(err)
	}

	version = "v2"
	valid = false
	if err := u.Check(context.Background()); err == nil {
		t.Fatal("expected invalid download error")
	}
	if reloads != 1 {
		t.Fatalf("reloads after failure = %d", reloads)
	}
	nowCity, err := os.ReadFile(CityPath(dest))
	if err != nil {
		t.Fatal(err)
	}
	if string(nowCity) != string(oldCity) {
		t.Fatal("old database must stay in place after invalid update")
	}
	if st := u.Status(); st.LastError == "" {
		t.Fatal("last error not reported")
	}
}
