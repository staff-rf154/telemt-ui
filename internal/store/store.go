package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Sentinel errors returned by the store.
var (
	ErrClosed     = errors.New("store: closed")
	ErrQueueFull  = errors.New("store: write queue is full")
	ErrDropped    = errors.New("store: low-priority write dropped")
	ErrNotFound   = errors.New("store: not found")
	ErrUserExists = errors.New("store: user already exists")
)

// Options tunes the write queue and connection pools.
type Options struct {
	HighQueueCap    int
	LowQueueCap     int
	BatchSize       int
	BatchWait       time.Duration
	ReaderConns     int
	ShutdownTimeout time.Duration
	Logf            func(format string, args ...any)
}

func (o Options) withDefaults() Options {
	if o.HighQueueCap <= 0 {
		o.HighQueueCap = 1024
	}
	if o.LowQueueCap <= 0 {
		o.LowQueueCap = 1024
	}
	if o.BatchSize <= 0 {
		o.BatchSize = 100
	}
	if o.BatchWait <= 0 {
		o.BatchWait = 200 * time.Millisecond
	}
	if o.ReaderConns <= 0 {
		o.ReaderConns = 8
	}
	if o.ShutdownTimeout <= 0 {
		o.ShutdownTimeout = 10 * time.Second
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return o
}

// Store is a SQLite-backed store with a single writer and a reader pool.
type Store struct {
	path    string
	writer  *sql.DB
	reader  *sql.DB
	opts    Options
	metrics *Metrics

	highCh chan *writeOp
	lowCh  chan *writeOp
	stopCh chan struct{}

	mu     sync.RWMutex
	closed bool
	wg     sync.WaitGroup
}

// Open opens (and migrates) the SQLite database at path.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	opts = opts.withDefaults()
	if path == "" {
		return nil, errors.New("store: empty database path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("store: create data dir: %w", err)
		}
	}

	writer, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("store: open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	if err := writer.PingContext(ctx); err != nil {
		writer.Close()
		return nil, fmt.Errorf("store: ping writer: %w", err)
	}
	if err := migrate(ctx, writer); err != nil {
		writer.Close()
		return nil, err
	}

	reader, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("store: open reader: %w", err)
	}
	reader.SetMaxOpenConns(opts.ReaderConns)
	reader.SetMaxIdleConns(opts.ReaderConns)
	if err := reader.PingContext(ctx); err != nil {
		reader.Close()
		writer.Close()
		return nil, fmt.Errorf("store: ping reader: %w", err)
	}

	s := &Store{
		path:    path,
		writer:  writer,
		reader:  reader,
		opts:    opts,
		metrics: newMetrics(),
		highCh:  make(chan *writeOp, opts.HighQueueCap),
		lowCh:   make(chan *writeOp, opts.LowQueueCap),
		stopCh:  make(chan struct{}),
	}
	s.wg.Add(1)
	go s.worker()
	return s, nil
}

func dsn(path string) string {
	return "file:" + path +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(ON)"
}

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// MetricsHandler exposes Prometheus metrics for this store.
func (s *Store) MetricsHandler() http.Handler { return s.metrics.handler() }

// Ping verifies the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	return s.reader.PingContext(ctx)
}

// Close stops accepting writes, drains the queue and closes the database.
func (s *Store) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.stopCh)
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}

	var errs []error
	if err := s.writer.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := s.reader.Close(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// User is a UI account.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	Role         string
	Disabled     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	LastLoginAt  *time.Time
}

// CreateUser inserts a UI user. Returns ErrUserExists on duplicate username.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash, role string) (User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return User{}, errors.New("store: empty username")
	}
	if passwordHash == "" {
		return User{}, errors.New("store: empty password hash")
	}
	if role != "admin" && role != "viewer" {
		return User{}, fmt.Errorf("store: invalid role %q", role)
	}
	id, err := newID()
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC()
	u := User{
		ID:           id,
		Username:     username,
		PasswordHash: passwordHash,
		Role:         role,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	err = s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO ui_users (id, username, password_hash, role, disabled, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 0, ?, ?)`,
			u.ID, u.Username, u.PasswordHash, u.Role, now.Unix(), now.Unix())
		return err
	})
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrUserExists
		}
		return User{}, err
	}
	return u, nil
}

// GetUserByUsername loads a UI user by username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, error) {
	row := s.reader.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, disabled, created_at, updated_at, last_login_at
		 FROM ui_users WHERE username = ?`, username)
	var (
		u        User
		disabled int
		created  int64
		updated  int64
		last     sql.NullInt64
	)
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &disabled, &created, &updated, &last); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, err
	}
	u.Disabled = disabled != 0
	u.CreatedAt = time.Unix(created, 0).UTC()
	u.UpdatedAt = time.Unix(updated, 0).UTC()
	if last.Valid {
		t := time.Unix(last.Int64, 0).UTC()
		u.LastLoginAt = &t
	}
	return u, nil
}

// ListUsers returns all UI users ordered by username.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, username, password_hash, role, disabled, created_at, updated_at, last_login_at
		 FROM ui_users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var (
			u        User
			disabled int
			created  int64
			updated  int64
			last     sql.NullInt64
		)
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &disabled, &created, &updated, &last); err != nil {
			return nil, err
		}
		u.Disabled = disabled != 0
		u.CreatedAt = time.Unix(created, 0).UTC()
		u.UpdatedAt = time.Unix(updated, 0).UTC()
		if last.Valid {
			t := time.Unix(last.Int64, 0).UTC()
			u.LastLoginAt = &t
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// CountUsers returns the number of UI users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM ui_users`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// AuditEvent is one audit log record.
type AuditEvent struct {
	ID            int64
	TS            int64
	ActorID       string
	ActorUsername string
	ActorIP       string
	ActorCountry  string
	Action        string
	Target        string
	Details       string
}

// AppendAudit enqueues a low-priority audit record.
func (s *Store) AppendAudit(ctx context.Context, ev AuditEvent) error {
	if ev.Action == "" {
		return errors.New("store: empty audit action")
	}
	now := time.Now().UTC().Unix()
	if ev.TS == 0 {
		ev.TS = now
	}
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO audit_events
			 (ts, actor_id, actor_username, actor_ip, actor_country, action, target, details, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ev.TS, ev.ActorID, ev.ActorUsername, ev.ActorIP, ev.ActorCountry, ev.Action, ev.Target, ev.Details, now)
		return err
	})
}

// CountAudit returns the number of audit records.
func (s *Store) CountAudit(ctx context.Context) (int64, error) {
	var n int64
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// SetSetting upserts a key/value setting (high priority).
func (s *Store) SetSetting(ctx context.Context, key, value, valueType, updatedBy string) error {
	if key == "" {
		return errors.New("store: empty setting key")
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO settings (key, value, value_type, updated_at, updated_by)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(key) DO UPDATE SET
			   value = excluded.value,
			   value_type = excluded.value_type,
			   updated_at = excluded.updated_at,
			   updated_by = excluded.updated_by`,
			key, value, valueType, now, updatedBy)
		return err
	})
}

// GetSetting reads a setting value.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return value, err
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint")
}

func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("store: create schema_version: %w", err)
	}
	var current int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}

	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("store: read migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := migrationVersion(entry.Name())
		if err != nil {
			return err
		}
		if version <= current {
			continue
		}
		content, err := migrationsFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return fmt.Errorf("store: read migration %s: %w", entry.Name(), err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: begin migration %s: %w", entry.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, string(content)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: apply migration %s: %w", entry.Name(), err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_version (version, applied_at) VALUES (?, ?)`,
			version, time.Now().UTC().Unix()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: record migration %s: %w", entry.Name(), err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: commit migration %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func migrationVersion(name string) (int, error) {
	idx := strings.IndexByte(name, '_')
	if idx <= 0 {
		return 0, fmt.Errorf("store: invalid migration name %q", name)
	}
	v, err := strconv.Atoi(name[:idx])
	if err != nil {
		return 0, fmt.Errorf("store: invalid migration version %q: %w", name, err)
	}
	return v, nil
}

// Backup writes a consistent snapshot using VACUUM INTO.
func (s *Store) Backup(ctx context.Context, dest string) error {
	if dest == "" {
		return errors.New("store: empty backup path")
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("store: backup already exists: %s", dest)
	}
	quoted := "'" + strings.ReplaceAll(dest, "'", "''") + "'"
	_, err := s.writer.ExecContext(ctx, "VACUUM INTO "+quoted)
	return err
}
