package backups

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeDB(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func setTime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func TestNewPathAndList(t *testing.T) {
	dir := t.TempDir()
	rel1, full1, err := NewPath(dir, "copy.db")
	if err != nil {
		t.Fatalf("new path: %v", err)
	}
	writeDB(t, full1)
	rel2, full2, err := NewPath(dir, "copy.db")
	if err != nil {
		t.Fatalf("new path: %v", err)
	}
	writeDB(t, full2)
	if rel1 == rel2 {
		t.Fatalf("relative paths must be unique: %q", rel1)
	}

	entries := List(dir)
	if len(entries) != 2 {
		t.Fatalf("List() len = %d, want 2", len(entries))
	}
	names := map[string]bool{}
	for _, entry := range entries {
		names[entry.Name] = true
	}
	for _, rel := range []string{rel1, rel2} {
		if !names[rel] {
			t.Fatalf("List() missing %q: %+v", rel, entries)
		}
	}
}

func TestResolveRejectsUnsafeNames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"", "../x.db", "sub/../../x.db", "/x.db", "file.txt"} {
		if _, ok := Resolve(dir, name); ok {
			t.Fatalf("Resolve(%q) accepted unsafe name", name)
		}
	}
	got, ok := Resolve(dir, "sub/copy.db")
	if !ok || got != filepath.Join(dir, "sub", "copy.db") {
		t.Fatalf("Resolve(sub/copy.db) = %q, %v", got, ok)
	}
}

func TestMigrateLegacyMovesFilesIntoDirectories(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "telemt-ui-20260101-000000.db")
	writeDB(t, legacy)

	if err := MigrateLegacy(dir, nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy file still exists: %v", err)
	}
	moved := filepath.Join(dir, "telemt-ui-20260101-000000", "telemt-ui-20260101-000000.db")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("moved file: %v", err)
	}
	entries := List(dir)
	if len(entries) != 1 || entries[0].Name != "telemt-ui-20260101-000000/telemt-ui-20260101-000000.db" {
		t.Fatalf("List() = %+v", entries)
	}
}

func TestPruneRemovesOldDirectoriesAndLegacyFiles(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-10 * time.Hour)

	legacy := filepath.Join(dir, "legacy.db")
	writeDB(t, legacy)
	setTime(t, legacy, base.Add(-time.Hour))

	_, oldest, _ := NewPath(dir, "oldest.db")
	writeDB(t, oldest)
	setTime(t, oldest, base)

	_, middle, _ := NewPath(dir, "middle.db")
	writeDB(t, middle)
	setTime(t, middle, base.Add(time.Hour))

	_, newest, _ := NewPath(dir, "newest.db")
	writeDB(t, newest)
	setTime(t, newest, base.Add(2*time.Hour))

	Prune(dir, 2)

	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy file was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(oldest)); !os.IsNotExist(err) {
		t.Fatalf("oldest directory was not removed: %v", err)
	}
	if _, err := os.Stat(middle); err != nil {
		t.Fatalf("middle backup removed: %v", err)
	}
	if _, err := os.Stat(newest); err != nil {
		t.Fatalf("newest backup removed: %v", err)
	}
}
