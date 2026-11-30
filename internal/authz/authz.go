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
	// Only, when non-nil, narrows access to these inboxes (scoped API token).
	Only map[string]bool
	// ReadOnly caps every inbox at View (read-only API token).
	ReadOnly bool
}

// Narrowed reports whether an API token restricts this access, so global
// admin operations are refused even to admins.
func (a *Access) Narrowed() bool { return a != nil && (a.ReadOnly || a.Only != nil) }

// Load computes the access of p.
func Load(ctx context.Context, p *auth.Principal, grants store.GrantStore) (*Access, error) {
	if p == nil {
		return &Access{}, nil
	}
	a := &Access{Admin: p.IsAdmin()}
	if !a.Admin {
		roles, err := grants.ForUser(ctx, p.User.ID)
		if err != nil {
			return nil, err
		}
		a.Roles = roles
	}
	// A token never exceeds its owner: it can only narrow.
	if t := p.Token; t != nil {
		a.ReadOnly = t.ReadOnly
		if len(t.InboxIDs) > 0 {
			a.Only = make(map[string]bool, len(t.InboxIDs))
			for _, id := range t.InboxIDs {
				a.Only[id] = true
			}
		}
	}
	return a, nil
}

// Can reports whether the caller has at least level on inboxID.
func (a *Access) Can(inboxID string, level Level) bool {
	if a == nil {
		return false
	}
	if a.Only != nil && !a.Only[inboxID] {
		return false
	}
	if a.ReadOnly && level != View {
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
	switch {
	case !a.Can(inboxID, View):
		return ""
	case a.Can(inboxID, Manage):
		return store.InboxManager
	default:
		return store.InboxViewer
	}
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
