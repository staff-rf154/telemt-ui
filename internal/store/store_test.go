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
					_, _ = s.CountAudit(ctx)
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

	count, err := s.CountAudit(ctx)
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
	count, err := s2.CountAudit(ctx)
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
