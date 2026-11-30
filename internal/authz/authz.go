// Package authz decides what an authenticated caller may do. Admins can do
// everything; members only what their inbox grants allow.
package authz

import (
	"context"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Level is the access an operation needs on an inbox.
type Level int

// Levels.
const (
	View   Level = iota + 1 // read messages, mark read
	Manage                  // delete, settings, credentials, members
)

// Access is the caller's effective access.
type Access struct {
	Admin bool
	// Roles holds member grants keyed by inbox ID (empty for admins).
	Roles map[string]store.InboxRole
}

// Load computes the access of p.
func Load(ctx context.Context, p *auth.Principal, grants store.GrantStore) (*Access, error) {
	if p == nil {
		return &Access{}, nil
	}
	if p.IsAdmin() {
		return &Access{Admin: true}, nil
	}
	roles, err := grants.ForUser(ctx, p.User.ID)
	if err != nil {
		return nil, err
	}
	return &Access{Roles: roles}, nil
}

// Can reports whether the caller has at least level on inboxID.
func (a *Access) Can(inboxID string, level Level) bool {
	if a == nil {
		return false
	}
	if a.Admin {
		return true
	}
	switch a.Roles[inboxID] {
	case store.InboxManager:
		return true
	case store.InboxViewer:
		return level == View
	}
	return false
}

// Role returns the caller's effective role on inboxID ("" without access).
func (a *Access) Role(inboxID string) store.InboxRole {
	if a != nil && a.Admin {
		return store.InboxManager
	}
	if a == nil {
		return ""
	}
	return a.Roles[inboxID]
}

type ctxKey struct{}

// WithAccess returns ctx carrying a.
func WithAccess(ctx context.Context, a *Access) context.Context {
	return context.WithValue(ctx, ctxKey{}, a)
}

// FromContext returns the caller's access (no access when absent).
func FromContext(ctx context.Context) *Access {
	if a, ok := ctx.Value(ctxKey{}).(*Access); ok {
		return a
	}
	return &Access{}
}
