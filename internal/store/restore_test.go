package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInspectBackupRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := InspectBackup(context.Background(), path); !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("InspectBackup() error = %v, want ErrInvalidBackup", err)
	}
}

func TestPendingRestoreReplacesDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	s := openTest(t, Options{})
	if _, err := s.CreateUser(ctx, "admin", "hash", "admin"); err != nil {
		t.Fatalf("create user: %v", err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := s.Backup(ctx, backup); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if version, err := InspectBackup(ctx, backup); err != nil || version < 1 {
		t.Fatalf("InspectBackup() = %d, %v", version, err)
	}

	dbPath := s.Path()
	if err := s.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := RequestRestore(dbPath, backup); err != nil {
		t.Fatalf("request restore: %v", err)
	}
	applied, err := ApplyPendingRestore(dbPath, nil)
	if err != nil {
		t.Fatalf("apply restore: %v", err)
	}
	if !applied {
		t.Fatal("ApplyPendingRestore() did not apply")
	}
	if matches, _ := filepath.Glob(dbPath + ".pre-restore-*"); len(matches) != 1 {
		t.Fatalf("pre-restore copies = %v, want 1", matches)
	}

	restored, err := Open(ctx, dbPath, Options{})
	if err != nil {
		t.Fatalf("open restored: %v", err)
	}
	defer restored.Close(ctx)
	if _, err := restored.GetUserByUsername(ctx, "admin"); err != nil {
		t.Fatalf("user after restore: %v", err)
	}
}

func TestApplyPendingRestoreWithoutMarker(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	applied, err := ApplyPendingRestore(dbPath, nil)
	if err != nil {
		t.Fatalf("ApplyPendingRestore() error = %v", err)
	}
	if applied {
		t.Fatal("ApplyPendingRestore() applied without marker")
	}
}
