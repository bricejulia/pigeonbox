// Package users holds user use cases shared by the API, the CLI and the
// startup admin seed. Users are invite-only: they exist before first login.
package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// Service creates and updates users.
type Service struct {
	Users store.UserStore
	// Sessions, when set, are ended on deactivation.
	Sessions store.SessionStore
	// Tokens, when set, are revoked on deactivation.
	Tokens store.TokenStore
}

// NormalizeEmail validates a bare address ("a@b.test", no display name) and
// lowercases it.
func NormalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	a, err := mail.ParseAddress(email)
	if err != nil || a.Name != "" || a.Address != email {
		return "", fmt.Errorf("%w: invalid email %q", store.ErrInvalid, email)
	}
	return strings.ToLower(a.Address), nil
}

// Create adds an active, pending user.
func (s *Service) Create(ctx context.Context, email, name string, role store.Role) (*store.User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	switch role {
	case store.RoleAdmin, store.RoleMember:
	case "":
		role = store.RoleMember
	default:
		return nil, fmt.Errorf("%w: invalid role %q", store.ErrInvalid, role)
	}
	u := &store.User{Email: email, Name: strings.TrimSpace(name), Role: role, Active: true}
	if err := s.Users.Create(ctx, u); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil, fmt.Errorf("%w: a user with email %s already exists", store.ErrConflict, email)
		}
		return nil, err
	}
	return u, nil
}

// EnsureResult says what Ensure did.
type EnsureResult string

// Ensure outcomes.
const (
	Created   EnsureResult = "created"
	Promoted  EnsureResult = "promoted"
	Unchanged EnsureResult = "unchanged"
)

// EnsureAdmin makes sure an admin with email exists: it creates the user or
// promotes an existing member. It never demotes and never reactivates a
// deactivated user (an admin chose that).
func (s *Service) EnsureAdmin(ctx context.Context, email string) (*store.User, EnsureResult, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, "", err
	}
	u, err := s.Users.GetByEmail(ctx, email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		u, err = s.Create(ctx, email, "", store.RoleAdmin)
		if errors.Is(err, store.ErrConflict) {
			// Created concurrently (another replica or CLI): retry once.
			return s.EnsureAdmin(ctx, email)
		}
		return u, Created, err
	case err != nil:
		return nil, "", err
	case u.Role == store.RoleAdmin:
		return u, Unchanged, nil
	}
	u.Role = store.RoleAdmin
	if err := s.Users.Update(ctx, u); err != nil {
		return nil, "", err
	}
	return u, Promoted, nil
}

// Patch changes some fields of a user; nil fields are kept.
type Patch struct {
	Name   *string
	Role   *store.Role
	Active *bool
}

// ErrLastAdmin refuses to leave pigeonbox without an active admin.
var ErrLastAdmin = fmt.Errorf("%w: pigeonbox must keep at least one active admin", store.ErrConflict)

// Update applies p. Deactivating a user ends their sessions.
func (s *Service) Update(ctx context.Context, id string, p Patch) (*store.User, error) {
	u, err := s.Users.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	wasActiveAdmin := u.Active && u.Role == store.RoleAdmin
	if p.Name != nil {
		u.Name = strings.TrimSpace(*p.Name)
	}
	if p.Role != nil {
		if *p.Role != store.RoleAdmin && *p.Role != store.RoleMember {
			return nil, fmt.Errorf("%w: invalid role %q", store.ErrInvalid, *p.Role)
		}
		u.Role = *p.Role
	}
	if p.Active != nil {
		u.Active = *p.Active
	}
	if wasActiveAdmin && (!u.Active || u.Role != store.RoleAdmin) {
		if err := s.requireOtherAdmin(ctx, u.ID); err != nil {
			return nil, err
		}
	}
	if err := s.Users.Update(ctx, u); err != nil {
		return nil, err
	}
	if !u.Active && s.Sessions != nil {
		if err := s.Sessions.DeleteForUser(ctx, u.ID); err != nil {
			return nil, err
		}
	}
	if !u.Active && s.Tokens != nil {
		if err := s.Tokens.DeleteForUser(ctx, u.ID); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// Delete removes a user; their sessions and grants go with them.
func (s *Service) Delete(ctx context.Context, id string) error {
	u, err := s.Users.Get(ctx, id)
	if err != nil {
		return err
	}
	if u.Active && u.Role == store.RoleAdmin {
		if err := s.requireOtherAdmin(ctx, u.ID); err != nil {
			return err
		}
	}
	return s.Users.Delete(ctx, id)
}

func (s *Service) requireOtherAdmin(ctx context.Context, exceptID string) error {
	all, err := s.Users.List(ctx)
	if err != nil {
		return err
	}
	for _, o := range all {
		if o.ID != exceptID && o.Active && o.Role == store.RoleAdmin {
			return nil
		}
	}
	return ErrLastAdmin
}
