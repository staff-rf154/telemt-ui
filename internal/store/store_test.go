package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/auth"
)

func openTest(t *testing.T, opts Options) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(context.Background(), path, opts)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.Close(ctx)
	})
	return s
}

func countAudit(ctx context.Context, s *Store) (int64, error) {
	var n int64
	err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`).Scan(&n)
	return n, err
}

func TestCreateAndGetUser(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hash, err := auth.HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u, err := s.CreateUser(ctx, "admin", hash, "admin")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if u.ID == "" || u.Role != "admin" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if _, err := s.CreateUser(ctx, "admin", hash, "viewer"); err != ErrUserExists {
		t.Fatalf("expected ErrUserExists, got %v", err)
	}

	got, err := s.GetUserByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	ok, err := auth.VerifyPassword(got.PasswordHash, "correct-horse-battery")
	if err != nil || !ok {
		t.Fatalf("verify password: ok=%v err=%v", ok, err)
	}
	n, err := s.CountUsers(ctx)
	if err != nil || n != 1 {
		t.Fatalf("count users: n=%d err=%v", n, err)
	}
	users, err := s.ListUsers(ctx)
	if err != nil || len(users) != 1 || users[0].Username != "admin" {
		t.Fatalf("list users: %+v err=%v", users, err)
	}
	if _, err := s.GetUserByUsername(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestUserLastIPAndSessions(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hash, err := auth.HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u, err := s.CreateUser(ctx, "viewer", hash, "viewer")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := s.UpdateUserLastLogin(ctx, u.ID, "203.0.113.7"); err != nil {
		t.Fatalf("update last login: %v", err)
	}
	got, err := s.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.LastIP != "203.0.113.7" || got.LastLoginAt == nil {
		t.Fatalf("unexpected last login: ip=%q at=%v", got.LastIP, got.LastLoginAt)
	}

	now := time.Now().UTC()
	if _, err := s.CreateSession(ctx, u.ID, "hash-active", "csrf", "198.51.100.5", "ua", now.Add(time.Hour)); err != nil {
		t.Fatalf("create active session: %v", err)
	}
	if _, err := s.CreateSession(ctx, u.ID, "hash-expired", "csrf", "198.51.100.6", "ua", now.Add(-time.Hour)); err != nil {
		t.Fatalf("create expired session: %v", err)
	}
	sessions, err := s.ListUserSessions(ctx, u.ID)
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].IP != "198.51.100.5" {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}
}

func TestSettingRoundTrip(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.SetSetting(ctx, "links.host", "proxy.example.com", "string", "tester"); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	v, err := s.GetSetting(ctx, "links.host")
	if err != nil || v != "proxy.example.com" {
		t.Fatalf("get setting: %q err=%v", v, err)
	}
	if _, err := s.GetSetting(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStressAppendAuditAndReads(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const writes = 1000
	const readers = 16

	var wg sync.WaitGroup
	errCh := make(chan error, writes)
	for i := 0; i < writes; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.AppendAudit(ctx, AuditEvent{Action: "stress", Details: fmt.Sprintf("event-%d", i)}); err != nil {
				errCh <- err
			}
		}(i)
	}

	stop := make(chan struct{})
	var rg sync.WaitGroup
	for i := 0; i < readers; i++ {
		rg.Add(1)
		go func() {
			defer rg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_, _ = countAudit(ctx, s)
					time.Sleep(time.Millisecond)
				}
			}
		}()
	}

	wg.Wait()
	close(stop)
	rg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("append audit: %v", err)
	}

	count, err := countAudit(ctx, s)
	if err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if count != writes {
		t.Fatalf("expected %d audit rows, got %d", writes, count)
	}
}

func TestGracefulShutdownDrains(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drain.db")
	s, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const n = 50
	ops := make([]*writeOp, 0, n)
	now := time.Now().Unix()
	for i := 0; i < n; i++ {
		op, err := s.submit(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO audit_events (ts, action, created_at) VALUES (?, ?, ?)`,
				now, "shutdown", now)
			return err
		})
		if err != nil {
			t.Fatalf("submit %d: %v", i, err)
		}
		ops = append(ops, op)
	}

	closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer closeCancel()
	if err := s.Close(closeCtx); err != nil {
		t.Fatalf("close: %v", err)
	}
	for i, op := range ops {
		if err := <-op.done; err != nil {
			t.Fatalf("op %d failed: %v", i, err)
		}
	}

	s2, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() {
		c, cc := context.WithTimeout(context.Background(), 10*time.Second)
		defer cc()
		_ = s2.Close(c)
	}()
	count, err := countAudit(ctx, s2)
	if err != nil {
		t.Fatalf("count after reopen: %v", err)
	}
	if count != n {
		t.Fatalf("expected %d rows after drain, got %d", n, count)
	}
}

func TestCloseRejectsWrites(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := s.AppendAudit(ctx, AuditEvent{Action: "after-close"}); err != ErrClosed {
		t.Fatalf("expected ErrClosed, got %v", err)
	}
}

func TestUnusedTablesDropped(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dropped := []string{"ip_countries", "ui_webauthn", "secrets", "risk_events", "risk_thresholds"}
	for _, name := range dropped {
		var count int
		err := s.reader.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&count)
		if err != nil {
			t.Fatalf("check %s: %v", name, err)
		}
		if count != 0 {
			t.Errorf("table %s still exists", name)
		}
	}
}

func TestSetBackupScheduleReschedulesNextRun(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	started := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	oldNext := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	if err := s.SetBackupStatus(ctx, BackupStatus{
		LastStartedAt: &started, LastFinishedAt: &started, LastStatus: "ok", NextRunAt: &oldNext,
	}); err != nil {
		t.Fatalf("seed status: %v", err)
	}

	const interval = int64(2 * 60 * 60)
	if err := s.SetBackupSchedule(ctx, BackupSchedule{Enabled: true, IntervalSecs: interval, Keep: 7}); err != nil {
		t.Fatalf("set schedule: %v", err)
	}
	status, err := s.GetBackupStatus(ctx)
	if err != nil {
		t.Fatalf("get status: %v", err)
	}
	if status.NextRunAt == nil {
		t.Fatal("next_run_at not set after enabling schedule")
	}
	want := time.Now().UTC().Add(time.Duration(interval) * time.Second)
	if diff := status.NextRunAt.Sub(want); diff < -5*time.Second || diff > 5*time.Second {
		t.Fatalf("next_run_at = %v, want ~%v (diff %v)", status.NextRunAt, want, diff)
	}
	if !status.NextRunAt.Before(oldNext) {
		t.Fatalf("next_run_at not recalculated: %v >= %v", status.NextRunAt, oldNext)
	}

	if err := s.SetBackupSchedule(ctx, BackupSchedule{Enabled: false, IntervalSecs: interval, Keep: 7}); err != nil {
		t.Fatalf("disable schedule: %v", err)
	}
	status, err = s.GetBackupStatus(ctx)
	if err != nil {
		t.Fatalf("get status after disable: %v", err)
	}
	if status.NextRunAt != nil {
		t.Fatalf("next_run_at = %v, want nil after disabling schedule", status.NextRunAt)
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migrate.db")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := 0; i < 2; i++ {
		s, err := Open(ctx, path, Options{})
		if err != nil {
			t.Fatalf("open #%d: %v", i, err)
		}
		if err := s.Ping(ctx); err != nil {
			t.Fatalf("ping #%d: %v", i, err)
		}
		if err := s.Close(ctx); err != nil {
			t.Fatalf("close #%d: %v", i, err)
		}
	}
}
