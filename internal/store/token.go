package store

import (
	"context"
	"time"
)

// APIToken is a personal token acting as its owner, optionally narrowed to
// some inboxes and to read-only use. Only the SHA-256 of the secret is kept.
type APIToken struct {
	ID       string
	UserID   string
	Name     string
	ReadOnly bool
	// InboxIDs restricts the token to these inboxes; empty means all of the
	// owner's inboxes.
	InboxIDs   []string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
}

// TokenStore persists API tokens.
type TokenStore interface {
	// Create stores t with the hash of its secret. ID and CreatedAt are set when empty.
	Create(ctx context.Context, t *APIToken, hash []byte) error
	// GetByHash returns ErrNotFound for unknown hashes.
	GetByHash(ctx context.Context, hash []byte) (*APIToken, error)
	// ListForUser returns a user's tokens, newest first.
	ListForUser(ctx context.Context, userID string) ([]APIToken, error)
	// Delete removes a token of userID (ErrNotFound if it is not theirs).
	Delete(ctx context.Context, userID, id string) error
	DeleteForUser(ctx context.Context, userID string) error
	Touch(ctx context.Context, id string, at time.Time) error
}
