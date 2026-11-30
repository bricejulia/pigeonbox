package store

import (
	"context"
	"time"
)

// Session is a logged-in browser. ID is the SHA-256 of the cookie token, so
// a database leak does not leak usable sessions.
type Session struct {
	ID         []byte
	UserID     string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// SessionStore persists sessions.
type SessionStore interface {
	Create(ctx context.Context, s *Session) error
	Get(ctx context.Context, id []byte) (*Session, error)
	// Touch slides the expiry of a session.
	Touch(ctx context.Context, id []byte, lastSeen, expires time.Time) error
	Delete(ctx context.Context, id []byte) error
	// DeleteForUser ends every session of a user (logout everywhere,
	// deactivation).
	DeleteForUser(ctx context.Context, userID string) error
	// DeleteExpired removes sessions expired at now.
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}
