package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
)

// InboxSummary is an inbox as shown in the sidebar.
type InboxSummary struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	UnreadCount int       `json:"unreadCount"`
	Role        string    `json:"role" enum:"viewer,manager" doc:"Caller's role (admins are managers everywhere)"`
	CreatedAt   time.Time `json:"createdAt"`
}

// InboxList lists inboxes ordered by name.
type InboxList struct {
	Inboxes []InboxSummary `json:"inboxes"`
}

type inboxListOutput struct{ Body InboxList }

func registerInboxes(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "list-inboxes",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/inboxes",
		Summary:     "List the caller's inboxes with unread counts",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, _ *struct{}) (*inboxListOutput, error) {
		list, err := d.Inboxes.List(ctx)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		access := authz.FromContext(ctx)
		all := list[:0]
		for _, in := range list {
			if access.Can(in.ID, authz.View) {
				all = append(all, in)
			}
		}
		ids := make([]string, 0, len(all))
		for _, in := range all {
			ids = append(ids, in.ID)
		}
		unread, err := d.Messages.UnreadCounts(ctx, ids...)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		out := &inboxListOutput{Body: InboxList{Inboxes: make([]InboxSummary, 0, len(all))}}
		for _, in := range all {
			out.Body.Inboxes = append(out.Body.Inboxes, InboxSummary{
				ID: in.ID, Name: in.Name, UnreadCount: unread[in.ID], CreatedAt: in.CreatedAt,
				Role: string(access.Role(in.ID)),
			})
		}
		return out, nil
	})
}

// InboxDetail is one inbox.
type InboxDetail struct {
	InboxSummary
	UpdatedAt time.Time `json:"updatedAt"`
}

type inboxOutput struct{ Body InboxDetail }

type createInboxInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

type renameInboxInput struct {
	InboxID string `path:"inboxId"`
	Body    struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

// InboxChangedEvent is sent when an inbox is created, renamed or deleted.
type InboxChangedEvent struct {
	InboxID string `json:"inboxId"`
	Deleted bool   `json:"deleted,omitempty"`
}

func (d Deps) inboxDetail(ctx context.Context, id string) (*inboxOutput, error) {
	in, err := d.Inboxes.Get(ctx, id)
	if err != nil {
		return nil, storeErr(err, "inbox")
	}
	unread, err := d.Messages.UnreadCounts(ctx, id)
	if err != nil {
		return nil, storeErr(err, "inbox")
	}
	return &inboxOutput{Body: InboxDetail{
		InboxSummary: InboxSummary{
			ID: in.ID, Name: in.Name, UnreadCount: unread[in.ID], CreatedAt: in.CreatedAt,
			Role: string(authz.FromContext(ctx).Role(in.ID)),
		},
		UpdatedAt: in.UpdatedAt,
	}}, nil
}

func registerInboxCRUD(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID:   "create-inbox",
		Method:        http.MethodPost,
		Path:          Prefix + "/v1/inboxes",
		Summary:       "Create an inbox",
		Description:   "Generates its SMTP credentials (see get-inbox-smtp). Admins only.",
		Tags:          []string{"Inboxes"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createInboxInput) (*inboxOutput, error) {
		created, _, err := d.InboxService.Create(ctx, in.Body.Name)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		d.Events.Publish(events.Event{Kind: events.InboxChanged, InboxID: created.ID})
		return d.inboxDetail(ctx, created.ID)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-inbox",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/inboxes/{inboxId}",
		Summary:     "Get an inbox",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *inboxPathInput) (*inboxOutput, error) {
		return d.inboxDetail(ctx, in.InboxID)
	})

	huma.Register(a, huma.Operation{
		OperationID: "rename-inbox",
		Method:      http.MethodPatch,
		Path:        Prefix + "/v1/inboxes/{inboxId}",
		Summary:     "Rename an inbox",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *renameInboxInput) (*inboxOutput, error) {
		cur, err := d.Inboxes.Get(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		name := strings.TrimSpace(in.Body.Name)
		if name == "" {
			return nil, huma.Error422UnprocessableEntity("name must not be blank")
		}
		cur.Name = name
		if err := d.Inboxes.Update(ctx, cur); err != nil {
			return nil, storeErr(err, "inbox")
		}
		d.Events.Publish(events.Event{Kind: events.InboxChanged, InboxID: cur.ID})
		return d.inboxDetail(ctx, cur.ID)
	})

	huma.Register(a, huma.Operation{
		OperationID:   "delete-inbox",
		Method:        http.MethodDelete,
		Path:          Prefix + "/v1/inboxes/{inboxId}",
		Summary:       "Delete an inbox with all its messages",
		Description:   "Admins only. Its SMTP credentials stop working immediately.",
		Tags:          []string{"Inboxes"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *inboxPathInput) (*struct{}, error) {
		keys, err := d.Inboxes.Delete(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		deleteBlobs(ctx, d, keys)
		d.Events.Publish(events.Event{Kind: events.InboxChanged, InboxID: in.InboxID, Deleted: true})
		return nil, nil
	})
}
