package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/users"
)

// User is a user as seen by admins.
type User struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Role        string     `json:"role" enum:"admin,member"`
	Status      string     `json:"status" enum:"pending,active,deactivated" doc:"pending: never logged in"`
	CreatedAt   time.Time  `json:"createdAt"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
}

func toUser(u *store.User) User {
	status := "active"
	switch {
	case !u.Active:
		status = "deactivated"
	case u.Pending():
		status = "pending"
	}
	return User{
		ID: u.ID, Email: u.Email, Name: u.Name, Role: string(u.Role), Status: status,
		CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
	}
}

// UserList lists users ordered by email.
type UserList struct {
	Users []User `json:"users"`
}

// InitialGrant gives a new user access to an inbox.
type InitialGrant struct {
	InboxID string `json:"inboxId"`
	Role    string `json:"role" enum:"viewer,manager"`
}

type createUserInput struct {
	Body struct {
		Email  string         `json:"email" format:"email"`
		Name   string         `json:"name,omitempty" doc:"Replaced by the identity provider's name at login"`
		Role   string         `json:"role,omitempty" enum:"admin,member" default:"member"`
		Grants []InitialGrant `json:"grants,omitempty" doc:"Inbox access ready at first login"`
	}
}

type updateUserInput struct {
	ID   string `path:"id"`
	Body struct {
		Name   *string `json:"name,omitempty"`
		Role   *string `json:"role,omitempty" enum:"admin,member"`
		Active *bool   `json:"active,omitempty" doc:"false deactivates: login refused, sessions ended"`
	}
}

type userIDInput struct {
	ID string `path:"id"`
}

type userOutput struct{ Body User }

type userListOutput struct{ Body UserList }

func userErr(err error) error {
	if errors.Is(err, users.ErrLastAdmin) {
		return huma.Error409Conflict("pigeonbox must keep at least one active admin")
	}
	return storeErr(err, "user")
}

func registerUsers(a huma.API, d Deps) {
	svc := &users.Service{Users: d.Users}
	if d.Auth != nil && d.Auth.Sessions != nil {
		svc.Sessions = d.Auth.Sessions.Store
	}
	if d.Tokens != nil {
		svc.Tokens = d.Tokens.Store
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-users",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/users",
		Summary:     "List users",
		Tags:        []string{"Users"},
	}, func(ctx context.Context, _ *struct{}) (*userListOutput, error) {
		all, err := d.Users.List(ctx)
		if err != nil {
			return nil, userErr(err)
		}
		out := &userListOutput{Body: UserList{Users: make([]User, 0, len(all))}}
		for i := range all {
			out.Body.Users = append(out.Body.Users, toUser(&all[i]))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "create-user",
		Method:        http.MethodPost,
		Path:          Prefix + "/v1/users",
		Summary:       "Invite a user",
		Description:   "The user can log in with the identity provider once created. No email is sent.",
		Tags:          []string{"Users"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createUserInput) (*userOutput, error) {
		// Validate grants first so a bad inbox ID does not leave a half-made user.
		for _, g := range in.Body.Grants {
			if _, err := d.Inboxes.Get(ctx, g.InboxID); err != nil {
				return nil, huma.Error422UnprocessableEntity("unknown inbox " + g.InboxID)
			}
		}
		u, err := svc.Create(ctx, in.Body.Email, in.Body.Name, store.Role(in.Body.Role))
		if err != nil {
			return nil, userErr(err)
		}
		for _, g := range in.Body.Grants {
			if err := d.Grants.Set(ctx, &store.Grant{
				InboxID: g.InboxID, UserID: u.ID, Role: store.InboxRole(g.Role), GrantedBy: grantor(ctx),
			}); err != nil {
				return nil, storeErr(err, "inbox")
			}
		}
		return &userOutput{Body: toUser(u)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-user",
		Method:      http.MethodPatch,
		Path:        Prefix + "/v1/users/{id}",
		Summary:     "Rename, change role, deactivate or reactivate a user",
		Tags:        []string{"Users"},
	}, func(ctx context.Context, in *updateUserInput) (*userOutput, error) {
		p := users.Patch{Name: in.Body.Name, Active: in.Body.Active}
		if in.Body.Role != nil {
			r := store.Role(*in.Body.Role)
			p.Role = &r
		}
		u, err := svc.Update(ctx, in.ID, p)
		if err != nil {
			return nil, userErr(err)
		}
		d.Events.Publish(events.Event{Kind: events.AccessChanged, UserID: u.ID})
		return &userOutput{Body: toUser(u)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "delete-user",
		Method:        http.MethodDelete,
		Path:          Prefix + "/v1/users/{id}",
		Summary:       "Delete a user",
		Description:   "Removes their grants and sessions. Prefer deactivating to keep the audit trail.",
		Tags:          []string{"Users"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *userIDInput) (*struct{}, error) {
		if err := svc.Delete(ctx, in.ID); err != nil {
			return nil, userErr(err)
		}
		d.Events.Publish(events.Event{Kind: events.AccessChanged, UserID: in.ID})
		return nil, nil
	})
}
