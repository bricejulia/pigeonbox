package store

import (
	"context"
	"time"
)

// Role is a global user role.
type Role string

// Global roles.
const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

// User is a person who can log in. Users are created by an admin (or the
// admin seed) before their first login; until then they are pending.
type User struct {
	ID    string
	Email string
	Name  string
	Role  Role
	// Active is false for deactivated users, who cannot log in.
	Active bool
	// OIDCIssuer and OIDCSubject are set at first login.
	OIDCIssuer  string
	OIDCSubject string
	CreatedAt   time.Time
	LastLoginAt *time.Time
}

// Pending reports whether the user has never logged in.
func (u *User) Pending() bool { return u.OIDCSubject == "" }

// UserStore persists users.
type UserStore interface {
	// Create inserts u. ID and CreatedAt are set when empty. ErrConflict
	// when the email is taken.
	Create(ctx context.Context, u *User) error
	Get(ctx context.Context, id string) (*User, error)
	// GetByEmail matches case-insensitively.
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByOIDC(ctx context.Context, issuer, subject string) (*User, error)
	// List returns all users ordered by email.
	List(ctx context.Context) ([]User, error)
	// Update saves email, name, role and active.
	Update(ctx context.Context, u *User) error
	// RecordLogin links the OIDC identity on first login and records the
	// login time; a non-empty name replaces the stored one. ErrConflict when
	// the user is already linked to another identity.
	RecordLogin(ctx context.Context, id, issuer, subject, name string, at time.Time) error
	Delete(ctx context.Context, id string) error
}
