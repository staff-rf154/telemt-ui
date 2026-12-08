// Package backups manages backup files and their retention.
package backups

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

// Entry is a backup file located inside the root backup directory.
// Name is a path relative to the root (for example "stamp/file.db").
type Entry struct {
	Name     string
	Size     int64
	Modified time.Time
}

func isDB(name string) bool {
	return len(name) > 3 && strings.HasSuffix(strings.ToLower(name), ".db")
}

// Create writes a consistent snapshot into a new directory under dir.
// It returns the full path to the created database file.
func Create(ctx context.Context, st *store.Store, dir string, now time.Time) (string, error) {
	filename := "telemt-ui-" + now.UTC().Format("20060102-150405") + ".db"
	_, full, err := NewPath(dir, filename)
	if err != nil {
		return "", err
	}
	if err := st.Backup(ctx, full); err != nil {
		_ = os.RemoveAll(filepath.Dir(full))
		return "", err
	}
	return full, nil
}

// NewPath allocates a new unique directory under dir and returns both the
// relative path ("dir/file") and the full path for the given filename.
func NewPath(dir, filename string) (string, string, error) {
	filename = filepath.Base(strings.TrimSpace(filename))
	if filename == "" || filename == "." || filename == string(filepath.Separator) {
		return "", "", errors.New("backups: empty file name")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", err
	}
	stem := strings.TrimSuffix(filename, filepath.Ext(filename))
	if stem == "" {
		stem = "backup"
	}
	for i := 0; ; i++ {
		name := stem
		if i > 0 {
			name = fmt.Sprintf("%s-%d", stem, i)
		}
		sub := filepath.Join(dir, name)
		if _, err := os.Stat(sub); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", "", err
		}
		if err := os.Mkdir(sub, 0o750); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", "", err
		}
		full := filepath.Join(sub, filename)
		return filepath.ToSlash(filepath.Join(name, filename)), full, nil
	}
}

// List returns all backup files in dir, including legacy files stored in
// the root and files inside per-backup directories. Newest entries come first.
func List(dir string) []Entry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []Entry{}
	}
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			sub := filepath.Join(dir, entry.Name())
			files, err := os.ReadDir(sub)
			if err != nil {
				continue
			}
			for _, file := range files {
				if file.IsDir() || !isDB(file.Name()) {
					continue
				}
				info, err := file.Info()
				if err != nil || !info.Mode().IsRegular() {
					continue
				}
				out = append(out, Entry{
					Name:     filepath.ToSlash(filepath.Join(entry.Name(), file.Name())),
					Size:     info.Size(),
					Modified: info.ModTime(),
				})
			}
			continue
		}
		if !isDB(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, Entry{Name: entry.Name(), Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Modified.Equal(out[j].Modified) {
			return out[i].Name < out[j].Name
		}
		return out[i].Modified.After(out[j].Modified)
	})
	return out
}

// Resolve maps a relative backup name to a full path inside dir.
// It rejects absolute paths, traversal and non-.db files.
func Resolve(dir, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) {
		return "", false
	}
	if strings.HasPrefix(clean, ".."+string(filepath.Separator)) || !isDB(clean) {
		return "", false
	}
	full := filepath.Join(dir, clean)
	rel, err := filepath.Rel(dir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return full, true
}

// Prune keeps the newest keep backups and removes all older ones together
// with their directories. Legacy top-level files are removed as files.
func Prune(dir string, keep int) {
	if keep <= 0 {
		keep = 7
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		name string
		dir  bool
		mod  time.Time
	}
	var items []item
	for _, entry := range entries {
		if entry.IsDir() {
			mod, ok := dirModTime(filepath.Join(dir, entry.Name()))
			if !ok {
				continue
			}
			items = append(items, item{name: entry.Name(), dir: true, mod: mod})
			continue
		}
		if !isDB(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, item{name: entry.Name(), mod: info.ModTime()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod.Before(items[j].mod) })
	for len(items) > keep {
		path := filepath.Join(dir, items[0].name)
		if items[0].dir {
			_ = os.RemoveAll(path)
		} else {
			_ = os.Remove(path)
		}
		items = items[1:]
	}
}

func dirModTime(dir string) (time.Time, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, false
	}
	var newest time.Time
	found := false
	for _, entry := range entries {
		if entry.IsDir() || !isDB(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if !found || info.ModTime().After(newest) {
			newest = info.ModTime()
			found = true
		}
	}
	return newest, found
}

// MigrateLegacy moves top-level .db files into same-named directories.
func MigrateLegacy(dir string, logf func(string, ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !isDB(entry.Name()) {
			continue
		}
		stem := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if stem == "" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			logf("backups: inspect %s: %v", entry.Name(), err)
			continue
		}
		target := filepath.Join(dir, stem)
		if err := os.MkdirAll(target, 0o750); err != nil {
			logf("backups: create directory for %s: %v", entry.Name(), err)
			continue
		}
		dst := filepath.Join(target, entry.Name())
		if _, err := os.Stat(dst); err == nil {
			logf("backups: skip %s, %s already exists", entry.Name(), dst)
			continue
		}
		if err := os.Rename(filepath.Join(dir, entry.Name()), dst); err != nil {
			logf("backups: move %s: %v", entry.Name(), err)
			continue
		}
		_ = os.Chtimes(target, info.ModTime(), info.ModTime())
		logf("backups: moved %s into %s", entry.Name(), stem)
	}
	return nil
}
