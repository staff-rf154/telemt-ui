package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Session is a UI session. TokenHash is SHA-256 of the opaque cookie token.
type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	CSRF       string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
	LastSeenAt *time.Time
}

// GetUserByID loads a UI user by primary key.
func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	row := s.reader.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, disabled, created_at, updated_at, last_login_at, last_ip
		 FROM ui_users WHERE id = ?`, id)
	return scanUser(row)
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		u        User
		disabled int
		created  int64
		updated  int64
		last     sql.NullInt64
		lastIP   sql.NullString
	)
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &disabled, &created, &updated, &last, &lastIP); err != nil {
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
	if lastIP.Valid {
		u.LastIP = lastIP.String
	}
	return u, nil
}

// CountAdmins returns the number of enabled admin accounts.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ui_users WHERE role = 'admin' AND disabled = 0`).Scan(&n)
	return n, err
}

// UpdateUserLastLogin records a successful login and its IP.
func (s *Store) UpdateUserLastLogin(ctx context.Context, id, ip string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE ui_users SET last_login_at = ?, last_ip = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
			now, ip, now, id)
		return err
	})
}

// UpdateUserPassword replaces the password hash.
func (s *Store) UpdateUserPassword(ctx context.Context, id, hash string) error {
	if hash == "" {
		return errors.New("store: empty password hash")
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE ui_users SET password_hash = ?, updated_at = ? WHERE id = ?`, hash, now, id)
		return err
	})
}

// UpdateUser updates role and disabled flag.
func (s *Store) UpdateUser(ctx context.Context, id, role string, disabled bool) error {
	if role != "admin" && role != "viewer" {
		return fmt.Errorf("store: invalid role %q", role)
	}
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE ui_users SET role = ?, disabled = ?, updated_at = ? WHERE id = ?`,
			role, boolInt(disabled), now, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// DeleteUser removes a UI user and all their sessions.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ui_sessions WHERE user_id = ?`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM ui_users WHERE id = ?`, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// CreateSession inserts a session.
func (s *Store) CreateSession(ctx context.Context, userID, tokenHash, csrf, ip, ua string, expires time.Time) (Session, error) {
	if userID == "" || tokenHash == "" {
		return Session{}, errors.New("store: empty session fields")
	}
	id, err := newID()
	if err != nil {
		return Session{}, err
	}
	now := time.Now().UTC()
	sess := Session{
		ID:        id,
		UserID:    userID,
		TokenHash: tokenHash,
		CSRF:      csrf,
		CreatedAt: now,
		ExpiresAt: expires.UTC(),
		IP:        ip,
		UserAgent: ua,
	}
	err = s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO ui_sessions (id, user_id, token_hash, csrf_token, created_at, expires_at, ip, user_agent, last_seen_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sess.ID, sess.UserID, sess.TokenHash, sess.CSRF, sess.CreatedAt.Unix(), sess.ExpiresAt.Unix(), sess.IP, sess.UserAgent, now.Unix())
		return err
	})
	if err != nil {
		return Session{}, err
	}
	return sess, nil
}

// SessionWithUser is a session joined with its user.
type SessionWithUser struct {
	Session Session
	User    User
}

// GetSessionByTokenHash loads a session and its user.
func (s *Store) GetSessionByTokenHash(ctx context.Context, hash string) (SessionWithUser, error) {
	row := s.reader.QueryRowContext(ctx,
		`SELECT s.id, s.user_id, s.token_hash, s.csrf_token, s.created_at, s.expires_at, s.ip, s.user_agent, s.last_seen_at,
		        u.id, u.username, u.password_hash, u.role, u.disabled, u.created_at, u.updated_at, u.last_login_at, u.last_ip
		 FROM ui_sessions s JOIN ui_users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`, hash)
	var (
		sess     Session
		user     User
		created  int64
		expires  int64
		lastSeen sql.NullInt64
		disabled int
		uCreated int64
		uUpdated int64
		uLast    sql.NullInt64
		ip       sql.NullString
		ua       sql.NullString
		uLastIP  sql.NullString
	)
	err := row.Scan(
		&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRF, &created, &expires, &ip, &ua, &lastSeen,
		&user.ID, &user.Username, &user.PasswordHash, &user.Role, &disabled, &uCreated, &uUpdated, &uLast, &uLastIP,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SessionWithUser{}, ErrNotFound
		}
		return SessionWithUser{}, err
	}
	sess.CreatedAt = time.Unix(created, 0).UTC()
	sess.ExpiresAt = time.Unix(expires, 0).UTC()
	if lastSeen.Valid {
		t := time.Unix(lastSeen.Int64, 0).UTC()
		sess.LastSeenAt = &t
	}
	if ip.Valid {
		sess.IP = ip.String
	}
	if ua.Valid {
		sess.UserAgent = ua.String
	}
	user.Disabled = disabled != 0
	user.CreatedAt = time.Unix(uCreated, 0).UTC()
	user.UpdatedAt = time.Unix(uUpdated, 0).UTC()
	if uLast.Valid {
		t := time.Unix(uLast.Int64, 0).UTC()
		user.LastLoginAt = &t
	}
	if uLastIP.Valid {
		user.LastIP = uLastIP.String
	}
	return SessionWithUser{Session: sess, User: user}, nil
}

// ListUserSessions returns active sessions of a user, newest activity first.
func (s *Store) ListUserSessions(ctx context.Context, userID string) ([]Session, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, user_id, token_hash, csrf_token, created_at, expires_at, ip, user_agent, last_seen_at
		 FROM ui_sessions WHERE user_id = ? AND expires_at > ?
		 ORDER BY COALESCE(last_seen_at, created_at) DESC`, userID, time.Now().UTC().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var (
			sess     Session
			created  int64
			expires  int64
			lastSeen sql.NullInt64
			ip       sql.NullString
			ua       sql.NullString
			csrf     sql.NullString
		)
		if err := rows.Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &csrf, &created, &expires, &ip, &ua, &lastSeen); err != nil {
			return nil, err
		}
		sess.CSRF = csrf.String
		sess.CreatedAt = time.Unix(created, 0).UTC()
		sess.ExpiresAt = time.Unix(expires, 0).UTC()
		if lastSeen.Valid {
			t := time.Unix(lastSeen.Int64, 0).UTC()
			sess.LastSeenAt = &t
		}
		if ip.Valid {
			sess.IP = ip.String
		}
		if ua.Valid {
			sess.UserAgent = ua.String
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

// TouchSession updates last_seen_at.
func (s *Store) TouchSession(ctx context.Context, id string) error {
	now := time.Now().UTC().Unix()
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ui_sessions SET last_seen_at = ? WHERE id = ?`, now, id)
		return err
	})
}

// DeleteSession removes one session.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM ui_sessions WHERE id = ?`, id)
		return err
	})
}

// DeleteUserSessions removes all sessions of a user, optionally keeping one.
func (s *Store) DeleteUserSessions(ctx context.Context, userID, keepID string) error {
	return s.enqueue(ctx, prioHigh, func(ctx context.Context, tx *sql.Tx) error {
		if keepID == "" {
			_, err := tx.ExecContext(ctx, `DELETE FROM ui_sessions WHERE user_id = ?`, userID)
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM ui_sessions WHERE user_id = ? AND id <> ?`, userID, keepID)
		return err
	})
}

// CleanupExpiredSessions removes expired sessions.
func (s *Store) CleanupExpiredSessions(ctx context.Context, before time.Time) (int64, error) {
	var n int64
	err := s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM ui_sessions WHERE expires_at < ?`, before.Unix())
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		return nil
	})
	return n, err
}

// AddLoginAttempt records a failed login attempt.
func (s *Store) AddLoginAttempt(ctx context.Context, key string, ts time.Time) error {
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ui_login_attempts (key, ts) VALUES (?, ?)`, key, ts.Unix())
		return err
	})
}

// CountLoginAttempts counts attempts for key since the given time.
func (s *Store) CountLoginAttempts(ctx context.Context, key string, since time.Time) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ui_login_attempts WHERE key = ? AND ts >= ?`, key, since.Unix()).Scan(&n)
	return n, err
}

// ClearLoginAttempts removes attempts for key.
func (s *Store) ClearLoginAttempts(ctx context.Context, key string) error {
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM ui_login_attempts WHERE key = ?`, key)
		return err
	})
}

// CleanupLoginAttempts removes attempts older than before.
func (s *Store) CleanupLoginAttempts(ctx context.Context, before time.Time) error {
	return s.enqueue(ctx, prioLow, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM ui_login_attempts WHERE ts < ?`, before.Unix())
		return err
	})
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
