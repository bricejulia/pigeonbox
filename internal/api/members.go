package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/users"
)

// InboxMember is a user's access to an inbox.
type InboxMember struct {
	UserID    string    `json:"userId"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role" enum:"viewer,manager"`
	Active    bool      `json:"active" doc:"False for deactivated users"`
	GrantedBy string    `json:"grantedBy,omitempty" doc:"User ID of who granted the access"`
	CreatedAt time.Time `json:"createdAt"`
}

// MemberList lists an inbox's members ordered by email.
type MemberList struct {
	Members []InboxMember `json:"members"`
}

type memberListOutput struct{ Body MemberList }

type addMemberInput struct {
	InboxID string `path:"inboxId"`
	Body    struct {
		Email string `json:"email" format:"email" doc:"Email of an existing (invited) user"`
		Role  string `json:"role" enum:"viewer,manager"`
	}
}

type memberInput struct {
	InboxID string `path:"inboxId"`
	UserID  string `path:"userId"`
}

type setMemberInput struct {
	InboxID string `path:"inboxId"`
	UserID  string `path:"userId"`
	Body    struct {
		Role string `json:"role" enum:"viewer,manager"`
	}
}

type memberOutput struct{ Body InboxMember }

func toMember(m store.Member) InboxMember {
	return InboxMember{
		UserID: m.UserID, Email: m.Email, Name: m.Name, Role: string(m.Role), Active: m.Active,
		GrantedBy: m.GrantedBy, CreatedAt: m.CreatedAt,
	}
}

// grantor returns the caller's user ID for the audit field ("" in dev mode,
// whose user is not stored).
func grantor(ctx context.Context) string {
	if p := auth.FromContext(ctx); p != nil && !p.Dev {
		return p.User.ID
	}
	return ""
}

// guardLastManager refuses to leave an inbox without a manager, unless an
// admin does it (admins can always manage it).
func guardLastManager(ctx context.Context, d Deps, inboxID, userID string) error {
	if authz.FromContext(ctx).Admin {
		return nil
	}
	ms, err := d.Grants.Members(ctx, inboxID)
	if err != nil {
		return storeErr(err, "member")
	}
	managers, target := 0, false
	for _, m := range ms {
		if m.Role == store.InboxManager {
			managers++
			target = target || m.UserID == userID
		}
	}
	if target && managers == 1 {
		return huma.Error409Conflict("an inbox must keep at least one manager; ask an admin")
	}
	return nil
}

func findMember(ctx context.Context, d Deps, inboxID, userID string) (*store.Member, error) {
	ms, err := d.Grants.Members(ctx, inboxID)
	if err != nil {
		return nil, storeErr(err, "member")
	}
	for i := range ms {
		if ms[i].UserID == userID {
			return &ms[i], nil
		}
	}
	return nil, huma.Error404NotFound("member not found")
}

func registerMembers(a huma.API, d Deps) {
	base := Prefix + "/v1/inboxes/{inboxId}/members"

	huma.Register(a, huma.Operation{
		OperationID: "list-inbox-members",
		Method:      http.MethodGet,
		Path:        base,
		Summary:     "List who can access an inbox",
		Description: "Admins have access to every inbox and are not listed.",
		Tags:        []string{"Members"},
	}, func(ctx context.Context, in *inboxPathInput) (*memberListOutput, error) {
		ms, err := d.Grants.Members(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "member")
		}
		out := &memberListOutput{Body: MemberList{Members: make([]InboxMember, 0, len(ms))}}
		for _, m := range ms {
			out.Body.Members = append(out.Body.Members, toMember(m))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "add-inbox-member",
		Method:      http.MethodPost,
		Path:        base,
		Summary:     "Give a user access to an inbox",
		Description: "The user must already exist (invite-only: an admin creates users). Replaces an existing role.",
		Tags:        []string{"Members"},
	}, func(ctx context.Context, in *addMemberInput) (*memberOutput, error) {
		email, err := users.NormalizeEmail(in.Body.Email)
		if err != nil {
			return nil, storeErr(err, "user")
		}
		u, err := d.Users.GetByEmail(ctx, email)
		if errors.Is(err, store.ErrNotFound) {
			return nil, huma.Error404NotFound("no user with this email; an admin must invite them first")
		}
		if err != nil {
			return nil, storeErr(err, "user")
		}
		if in.Body.Role != string(store.InboxManager) {
			if err := guardLastManager(ctx, d, in.InboxID, u.ID); err != nil {
				return nil, err
			}
		}
		g := &store.Grant{InboxID: in.InboxID, UserID: u.ID, Role: store.InboxRole(in.Body.Role), GrantedBy: grantor(ctx)}
		if err := d.Grants.Set(ctx, g); err != nil {
			return nil, storeErr(err, "inbox")
		}
		d.Events.Publish(events.Event{Kind: events.AccessChanged, UserID: u.ID})
		m, err := findMember(ctx, d, in.InboxID, u.ID)
		if err != nil {
			return nil, err
		}
		return &memberOutput{Body: toMember(*m)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-inbox-member",
		Method:      http.MethodPut,
		Path:        base + "/{userId}",
		Summary:     "Change a member's role",
		Tags:        []string{"Members"},
	}, func(ctx context.Context, in *setMemberInput) (*memberOutput, error) {
		if _, err := findMember(ctx, d, in.InboxID, in.UserID); err != nil {
			return nil, err
		}
		if in.Body.Role != string(store.InboxManager) {
			if err := guardLastManager(ctx, d, in.InboxID, in.UserID); err != nil {
				return nil, err
			}
		}
		g := &store.Grant{InboxID: in.InboxID, UserID: in.UserID, Role: store.InboxRole(in.Body.Role), GrantedBy: grantor(ctx)}
		if err := d.Grants.Set(ctx, g); err != nil {
			return nil, storeErr(err, "member")
		}
		d.Events.Publish(events.Event{Kind: events.AccessChanged, UserID: in.UserID})
		m, err := findMember(ctx, d, in.InboxID, in.UserID)
		if err != nil {
			return nil, err
		}
		return &memberOutput{Body: toMember(*m)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "remove-inbox-member",
		Method:        http.MethodDelete,
		Path:          base + "/{userId}",
		Summary:       "Revoke a user's access to an inbox",
		Tags:          []string{"Members"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *memberInput) (*struct{}, error) {
		if err := guardLastManager(ctx, d, in.InboxID, in.UserID); err != nil {
			return nil, err
		}
		if err := d.Grants.Delete(ctx, in.InboxID, in.UserID); err != nil {
			return nil, storeErr(err, "member")
		}
		d.Events.Publish(events.Event{Kind: events.AccessChanged, UserID: in.UserID})
		return nil, nil
	})
}
