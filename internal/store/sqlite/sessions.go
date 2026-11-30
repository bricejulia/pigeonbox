package sqlite

import (
	"context"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// SessionStore implements store.SessionStore.
type SessionStore struct {
	db *DB
}

var _ store.SessionStore = (*SessionStore)(nil)

// NewSessionStore returns a SessionStore backed by db.
func NewSessionStore(db *DB) *SessionStore { return &SessionStore{db: db} }

// Create implements store.SessionStore.
func (s *SessionStore) Create(ctx context.Context, ss *store.Session) error {
	_, err := s.db.Write.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		ss.ID, ss.UserID, toMillis(ss.CreatedAt), toMillis(ss.LastSeenAt), toMillis(ss.ExpiresAt))
	return mapErr(err)
}

// Get implements store.SessionStore.
func (s *SessionStore) Get(ctx context.Context, id []byte) (*store.Session, error) {
	var (
		ss                         store.Session
		created, seen, expiresAtMs int64
	)
	err := s.db.Read.QueryRowContext(ctx,
		`SELECT id, user_id, created_at, last_seen_at, expires_at FROM sessions WHERE id = ?`, id).
		Scan(&ss.ID, &ss.UserID, &created, &seen, &expiresAtMs)
	if err != nil {
		return nil, mapErr(err)
	}
	ss.CreatedAt, ss.LastSeenAt, ss.ExpiresAt = fromMillis(created), fromMillis(seen), fromMillis(expiresAtMs)
	return &ss, nil
}

// Touch implements store.SessionStore.
func (s *SessionStore) Touch(ctx context.Context, id []byte, lastSeen, expires time.Time) error {
	res, err := s.db.Write.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
		toMillis(lastSeen), toMillis(expires), id)
	if err != nil {
		return err
	}
	return requireOne(res)
}

// Delete implements store.SessionStore.
func (s *SessionStore) Delete(ctx context.Context, id []byte) error {
	_, err := s.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// DeleteForUser implements store.SessionStore.
func (s *SessionStore) DeleteForUser(ctx context.Context, userID string) error {
	_, err := s.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// DeleteExpired implements store.SessionStore.
func (s *SessionStore) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.Write.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, toMillis(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
