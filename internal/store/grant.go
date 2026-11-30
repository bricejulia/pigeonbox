package store

import (
	"context"
	"time"
)

// InboxRole is a user's role on one inbox.
type InboxRole string

// Inbox roles. Managers can also delete messages, change settings and
// credentials, and grant access.
const (
	InboxViewer  InboxRole = "viewer"
	InboxManager InboxRole = "manager"
)

// Valid reports whether r is a known inbox role.
func (r InboxRole) Valid() bool { return r == InboxViewer || r == InboxManager }

// Grant gives a user a role on an inbox.
type Grant struct {
	InboxID string
	UserID  string
	Role    InboxRole
	// GrantedBy is empty when unknown (dev mode, deleted user).
	GrantedBy string
	CreatedAt time.Time
}

// Member is a grant with the user's identity, for member lists.
type Member struct {
	Grant
	Email  string
	Name   string
	Active bool
}

// GrantStore persists inbox grants.
type GrantStore interface {
	// Set creates or replaces the grant of g.UserID on g.InboxID; CreatedAt
	// is set when empty. ErrNotFound when the inbox or user does not exist.
	Set(ctx context.Context, g *Grant) error
	Delete(ctx context.Context, inboxID, userID string) error
	// ForUser returns the user's roles keyed by inbox ID.
	ForUser(ctx context.Context, userID string) (map[string]InboxRole, error)
	// Members returns the grants of an inbox ordered by email.
	Members(ctx context.Context, inboxID string) ([]Member, error)
}
