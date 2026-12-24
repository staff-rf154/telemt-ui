package collector

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/geo"
	"github.com/staff-rf154/telemt-ui/internal/metrics"
	"github.com/staff-rf154/telemt-ui/internal/store"
	"github.com/staff-rf154/telemt-ui/internal/telemtclient"
)

func TestStatusReflectsStartedLoop(t *testing.T) {
	c := New(nil, nil, nil, nil, log.New(io.Discard, "", 0), time.Hour)
	if c.Status().Running {
		t.Fatal("collector is running before Start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Start(ctx)
		close(done)
	}()

	waitFor(t, func() bool { return c.Status().Running })
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("collector did not stop after context cancel")
	}
	if c.Status().Running {
		t.Fatal("collector still reports running after stop")
	}
}

func TestRunOnceCountsTotalOctetsDelta(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"), store.Options{})
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	defer func() { _ = st.Close(ctx) }()

	var total atomic.Int64
	srv := newFakeTelemt(t, &total)
	defer srv.Close()

	c := New(st, telemtclient.New(srv.URL, "token", time.Second), geo.New(geo.Paths{}, nil), metrics.New(), log.New(io.Discard, "", 0), time.Hour)

	total.Store(100)
	if err := c.RunOnce(ctx); err != nil {
		t.Fatalf("first run: %v", err)
	}
	client, err := st.GetClientByUsername(ctx, "default")
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	waitFor(t, func() bool {
		value, err := st.GetClientTrafficCounter(ctx, client.ID)
		return err == nil && value == 100
	})

	total.Store(150)
	if err := c.RunOnce(ctx); err != nil {
		t.Fatalf("second run: %v", err)
	}
	waitFor(t, func() bool {
		totals, err := st.GetTrafficTotals(ctx, client.ID)
		return err == nil && totals.BytesOut == 50
	})
	waitFor(t, func() bool {
		got, err := st.GetClientByUsername(ctx, "default")
		return err == nil && got.TrafficToday == 50
	})
}

func newFakeTelemt(t *testing.T, total *atomic.Int64) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/stats/summary", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, map[string]any{"configured_users": 1})
	})
	mux.HandleFunc("/v1/users", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, []map[string]any{{
			"username": "default", "enabled": true, "total_octets": total.Load(),
		}})
	})
	mux.HandleFunc("/v1/stats/users/quota", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, map[string]any{"users": []any{}})
	})
	mux.HandleFunc("/v1/stats/users/active-ips", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, []any{})
	})
	return httptest.NewServer(mux)
}

func writeEnvelope(t *testing.T, w http.ResponseWriter, data any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data}); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func TestRunOnceRecordsEachConnectionSeparately(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"), store.Options{})
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	defer func() { _ = st.Close(ctx) }()

	var active atomic.Value
	active.Store([]string{})
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/stats/summary", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, map[string]any{"configured_users": 1})
	})
	mux.HandleFunc("/v1/users", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, []map[string]any{{"username": "default", "enabled": true, "total_octets": 0}})
	})
	mux.HandleFunc("/v1/stats/users/quota", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, map[string]any{"users": []any{}})
	})
	mux.HandleFunc("/v1/stats/users/active-ips", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(t, w, []map[string]any{{"username": "default", "active_ips": active.Load()}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New(st, telemtclient.New(srv.URL, "token", time.Second), geo.New(geo.Paths{}, nil), metrics.New(), log.New(io.Discard, "", 0), time.Hour)
	run := func(ips []string) {
		active.Store(ips)
		if err := c.RunOnce(ctx); err != nil {
			t.Fatalf("run once: %v", err)
		}
	}
	run([]string{"203.0.113.10"})
	client, err := st.GetClientByUsername(ctx, "default")
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	waitFor(t, func() bool {
		items, err := st.ListIPHistory(ctx, client.ID, 10, 0)
		return err == nil && len(items) == 1
	})

	run([]string{"203.0.113.10"})
	items, err := st.ListIPHistory(ctx, client.ID, 10, 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("same active connection must stay one row: %+v err=%v", items, err)
	}

	run([]string{})
	run([]string{"203.0.113.10"})
	waitFor(t, func() bool {
		items, err := st.ListIPHistory(ctx, client.ID, 10, 0)
		return err == nil && len(items) == 2
	})
}
