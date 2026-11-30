package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/authz"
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
