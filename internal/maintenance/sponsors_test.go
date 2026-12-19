package maintenance

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

func TestRotateSponsorsBalances(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"), store.Options{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close(context.Background()) })

	sponsors := []store.Sponsor{
		{Name: "A", ADTag: "0123456789abcdef0123456789abcdef", Enabled: true},
		{Name: "B", ADTag: "fedcba9876543210fedcba9876543210", Enabled: true},
		{Name: "Off", ADTag: "00112233445566778899aabbccddeeff", Enabled: false},
	}
	for _, sp := range sponsors {
		if _, err := st.CreateSponsor(ctx, sp); err != nil {
			t.Fatalf("create sponsor: %v", err)
		}
	}
	for _, name := range []string{"a", "b", "c", "d"} {
		if _, err := st.CreateClient(ctx, store.Client{Username: name, Enabled: true}); err != nil {
			t.Fatalf("create client: %v", err)
		}
	}

	r := New(st, nil, log.New(io.Discard, "", 0), "")
	res, err := r.RotateSponsors(ctx, true)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if !res.Rotated || res.Assignments != 4 {
		t.Fatalf("unexpected result: %+v", res)
	}
	assignments, err := st.ListActiveSponsorAssignments(ctx)
	if err != nil || len(assignments) != 4 {
		t.Fatalf("assignments: n=%d err=%v", len(assignments), err)
	}
	seen := map[string]bool{}
	for _, a := range assignments {
		seen[a.SponsorName] = true
	}
	if len(seen) != 2 || seen["Off"] {
		t.Fatalf("expected balanced active sponsors, got %v", seen)
	}

	cfg, _ := st.GetSponsorSettings(ctx)
	if cfg.LastRotatedAt == nil {
		t.Fatal("last rotated not recorded")
	}

	res, err = r.RotateSponsors(ctx, false)
	if err != nil || res.Rotated {
		t.Fatalf("expected scheduled rotation to be skipped: %+v err=%v", res, err)
	}
}

func TestApplySponsorAssignsAllClients(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"), store.Options{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close(context.Background()) })

	sp, err := st.CreateSponsor(ctx, store.Sponsor{
		Name: "New", ADTag: "0123456789abcdef0123456789abcdef", Channel: "@new", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create sponsor: %v", err)
	}
	for _, name := range []string{"alice", "bob"} {
		if _, err := st.CreateClient(ctx, store.Client{Username: name, Enabled: true}); err != nil {
			t.Fatalf("create client: %v", err)
		}
	}

	var patched []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode patch: %v", err)
		}
		if body["user_ad_tag"] != sp.ADTag {
			t.Errorf("unexpected user_ad_tag: %v", body["user_ad_tag"])
		}
		patched = append(patched, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":{"username":"x"}}`))
	}))
	defer fake.Close()

	r := New(st, telemtclient.New(fake.URL, "token", time.Second), log.New(io.Discard, "", 0), "")
	res, err := r.ApplySponsor(ctx, sp)
	if err != nil {
		t.Fatalf("apply sponsor: %v", err)
	}
	if res.Assignments != 2 || res.Applied != 2 || len(patched) != 2 {
		t.Fatalf("unexpected result: %+v patched=%v", res, patched)
	}
	assignments, err := st.ListActiveSponsorAssignments(ctx)
	if err != nil || len(assignments) != 2 {
		t.Fatalf("assignments: n=%d err=%v", len(assignments), err)
	}
	for _, a := range assignments {
		if a.SponsorID != sp.ID || a.ADTag != sp.ADTag {
			t.Fatalf("unexpected assignment: %+v", a)
		}
	}
}
