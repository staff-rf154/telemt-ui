package httpapi

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/secretbox"
	"github.com/staff-rf154/telemt-ui/internal/store"
)

func newImportTestServer(t *testing.T) (*Server, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "import.db"), store.Options{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	box, err := secretbox.New("import-test-secret")
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	return &Server{store: st, secrets: box}, func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer closeCancel()
		_ = st.Close(closeCtx)
	}
}

func TestParseImportCSV(t *testing.T) {
	raw := []byte(strings.Join([]string{
		"username,secret,link,enabled,expires_at,note,last_ip,country,operator,unique_ips,max_tcp_conns,max_unique_ips,data_quota_bytes,rate_limit_up_bps,rate_limit_down_bps",
		"client_1,aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,ignored,true,2027-01-02T03:04:05Z,note,1.2.3.4,RU,op,2,10,20,1000,300,400",
		"client_2,,,false,,,,,,,,,,",
	}, "\n"))

	entries, err := parseImportCSV(raw)
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(entries))
	}
	first := entries[0]
	if first.err != nil {
		t.Fatalf("unexpected error: %v", first.err)
	}
	if first.username != "client_1" || first.body.Secret == nil || *first.body.Secret != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected first entry: %+v", first)
	}
	if first.body.Enabled == nil || !*first.body.Enabled {
		t.Fatal("enabled not parsed")
	}
	if first.body.Limits == nil || first.body.Limits.MaxTCPConns == nil || *first.body.Limits.MaxTCPConns != 10 {
		t.Fatalf("limits not parsed: %+v", first.body.Limits)
	}
	if first.body.Note == nil || *first.body.Note != "note" {
		t.Fatal("note not parsed")
	}
	if second := entries[1]; second.body.Enabled == nil || *second.body.Enabled {
		t.Fatalf("false enabled not parsed: %+v", second.body.Enabled)
	}
}

func TestParseImportJSON(t *testing.T) {
	array := []byte(`[{"username":"a","secret":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},{"username":"b"}]`)
	entries, err := parseImportJSON(array)
	if err != nil || len(entries) != 2 {
		t.Fatalf("array parse: entries=%d err=%v", len(entries), err)
	}
	if entries[0].username != "a" || entries[0].body.Secret == nil {
		t.Fatalf("unexpected first json entry: %+v", entries[0])
	}

	wrapped := []byte(`{"clients":[{"username":"c"}]}`)
	entries, err = parseImportJSON(wrapped)
	if err != nil || len(entries) != 1 || entries[0].username != "c" {
		t.Fatalf("wrapper parse: entries=%+v err=%v", entries, err)
	}

	if _, err := parseImportJSON([]byte(`{"name":"x"}`)); err == nil {
		t.Fatal("expected error for object without clients")
	}
}

func TestApplyImportCreatesAndUpdates(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	username := "client_1"
	secret := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	note := "first"
	enabled := true
	limits := clientLimitsBody{MaxTCPConns: int64Ptr(10)}
	entry := importEntry{
		row:      1,
		username: username,
		body:     clientBody{Username: &username, Secret: &secret, Note: &note, Enabled: &enabled, Limits: &limits},
	}

	status, err := srv.applyImportEntry(ctx, entry)
	if err != nil || status != "created" {
		t.Fatalf("create: status=%q err=%v", status, err)
	}
	created, err := srv.store.GetClientByUsername(ctx, username)
	if err != nil {
		t.Fatalf("get created: %v", err)
	}
	if decrypted, err := srv.secrets.DecryptString(created.SecretEnc); err != nil || decrypted != secret {
		t.Fatalf("secret mismatch: %q err=%v", decrypted, err)
	}
	if created.Limits.MaxTCPConns == nil || *created.Limits.MaxTCPConns != 10 {
		t.Fatalf("limits mismatch: %+v", created.Limits)
	}

	updateNote := "second"
	updateSecret := ""
	entry = importEntry{
		row:      2,
		username: username,
		body:     clientBody{Username: &username, Secret: &updateSecret, Note: &updateNote},
	}
	status, err = srv.applyImportEntry(ctx, entry)
	if err != nil || status != "updated" {
		t.Fatalf("update: status=%q err=%v", status, err)
	}
	updated, err := srv.store.GetClientByUsername(ctx, username)
	if err != nil {
		t.Fatalf("get updated: %v", err)
	}
	if updated.Note != "second" {
		t.Fatalf("note not updated: %q", updated.Note)
	}
	if decrypted, err := srv.secrets.DecryptString(updated.SecretEnc); err != nil || decrypted != secret {
		t.Fatalf("secret should be preserved: %q err=%v", decrypted, err)
	}
	if updated.Limits.MaxTCPConns == nil || *updated.Limits.MaxTCPConns != 10 {
		t.Fatalf("limits should be preserved when absent: %+v", updated.Limits)
	}
}

func TestApplyImportRejectsInvalidRows(t *testing.T) {
	srv, closeStore := newImportTestServer(t)
	defer closeStore()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	badName := "bad name"
	badSecret := "short"
	cases := []importEntry{
		{row: 1, username: badName, body: clientBody{Username: &badName}},
		{row: 2, username: "client_2", body: clientBody{Username: stringPtr("client_2"), Secret: &badSecret}},
	}
	for _, entry := range cases {
		if _, err := srv.applyImportEntry(ctx, entry); err == nil {
			t.Fatalf("expected error for row %d", entry.row)
		}
	}
}

func int64Ptr(v int64) *int64    { return &v }
func stringPtr(v string) *string { return &v }
