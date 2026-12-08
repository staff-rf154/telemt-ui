package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrInvalidBackup means the file cannot be used as a database backup.
var ErrInvalidBackup = errors.New("store: invalid backup file")

const restoreMarkerSuffix = ".restore"

// InspectBackup checks that path is a readable SQLite database and returns
// the highest applied schema version.
func InspectBackup(ctx context.Context, path string) (int, error) {
	if path == "" {
		return 0, ErrInvalidBackup
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		if err == nil {
			err = errors.New("is a directory")
		}
		return 0, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	defer db.Close()

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	if integrity != "ok" {
		return 0, fmt.Errorf("%w: integrity check: %s", ErrInvalidBackup, integrity)
	}
	var version int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&version); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	if version <= 0 {
		return 0, fmt.Errorf("%w: нет версии схемы", ErrInvalidBackup)
	}
	return version, nil
}

// SchemaVersion returns the current schema version of the store.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var version int
	err := s.reader.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&version)
	return version, err
}

// RequestRestore records a pending restore that is applied on the next start.
func RequestRestore(dbPath, backupPath string) error {
	if dbPath == "" || backupPath == "" {
		return errors.New("store: empty restore path")
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return fmt.Errorf("store: restore path: %w", err)
	}
	absBackup, err := filepath.Abs(backupPath)
	if err != nil {
		return fmt.Errorf("store: restore backup path: %w", err)
	}
	info, err := os.Stat(absBackup)
	if err != nil {
		return fmt.Errorf("store: restore backup: %w", err)
	}
	if info.IsDir() {
		return errors.New("store: restore backup is a directory")
	}
	if err := os.WriteFile(absDB+restoreMarkerSuffix, []byte(absBackup), 0o600); err != nil {
		return fmt.Errorf("store: write restore marker: %w", err)
	}
	return nil
}

// ApplyPendingRestore replaces dbPath with the pending backup, if any.
// It must be called before Store.Open.
func ApplyPendingRestore(dbPath string, logf func(string, ...any)) (bool, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if dbPath == "" {
		return false, nil
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return false, fmt.Errorf("store: restore path: %w", err)
	}
	marker := absDB + restoreMarkerSuffix
	data, err := os.ReadFile(marker)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: read restore marker: %w", err)
	}
	backup := strings.TrimSpace(string(data))
	if backup == "" {
		_ = os.Remove(marker)
		return false, errors.New("store: empty restore marker")
	}
	if info, err := os.Stat(backup); err != nil || info.IsDir() {
		_ = os.Remove(marker)
		logf("store: pending backup %q not available: %v", backup, err)
		return false, nil
	}

	if _, err := os.Stat(absDB); err == nil {
		prev := absDB + ".pre-restore-" + time.Now().UTC().Format("20060102-150405")
		if err := os.Rename(absDB, prev); err != nil {
			return false, fmt.Errorf("store: move current database: %w", err)
		}
		logf("store: previous database saved to %s", prev)
	}
	_ = os.Remove(absDB + "-wal")
	_ = os.Remove(absDB + "-shm")

	if err := copyFile(backup, absDB); err != nil {
		return false, fmt.Errorf("store: copy backup: %w", err)
	}
	if err := os.Remove(marker); err != nil {
		logf("store: remove restore marker: %v", err)
	}
	logf("store: database restored from %s", backup)
	return true, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
