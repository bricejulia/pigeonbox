package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// MessageSummary is a message as shown in a list.
type MessageSummary struct {
	ID             string          `json:"id" doc:"Message ID (UUIDv7)"`
	InboxID        string          `json:"inboxId"`
	Subject        string          `json:"subject"`
	From           []store.Address `json:"from"`
	To             []store.Address `json:"to"`
	Cc             []store.Address `json:"cc"`
	Bcc            []store.Address `json:"bcc" doc:"Envelope recipients absent from To and Cc"`
	Size           int64           `json:"size" doc:"Raw size in bytes"`
	HasAttachments bool            `json:"hasAttachments" doc:"True when a non-inline attachment is present"`
	IsRead         bool            `json:"isRead"`
	SentAt         *time.Time      `json:"sentAt,omitempty" doc:"Date header, when parseable"`
	ReceivedAt     time.Time       `json:"receivedAt"`
}

func summary(m *store.Message) MessageSummary {
	return MessageSummary{
		ID:             m.ID,
		InboxID:        m.InboxID,
		Subject:        m.Subject,
		From:           addrs(m.From),
		To:             addrs(m.To),
		Cc:             addrs(m.Cc),
		Bcc:            addrs(m.Bcc),
		Size:           m.Size,
		HasAttachments: m.HasAttachments,
		IsRead:         m.IsRead,
		SentAt:         m.SentAt,
		ReceivedAt:     m.ReceivedAt,
	}
}

// addrs keeps JSON arrays non-null.
func addrs(a []store.Address) []store.Address {
	if a == nil {
		return []store.Address{}
	}
	return a
}

// MessageList is one page of messages, newest first.
type MessageList struct {
	Messages   []MessageSummary `json:"messages"`
	NextCursor string           `json:"nextCursor,omitempty" doc:"Pass as cursor to get the next page; absent on the last page"`
}

type listMessagesInput struct {
	InboxID        string `path:"inboxId"`
	Search         string `query:"search" maxLength:"200" doc:"Case-insensitive substring of subject, from, to or cc"`
	HasAttachments string `query:"has_attachments" enum:"true,false" doc:"Filter on non-inline attachments"`
	Limit          int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
	Cursor         string `query:"cursor" maxLength:"200"`
}

type listMessagesOutput struct{ Body MessageList }

func registerMessages(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "list-messages",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/inboxes/{inboxId}/messages",
		Summary:     "List messages of an inbox",
		Tags:        []string{"Messages"},
	}, func(ctx context.Context, in *listMessagesInput) (*listMessagesOutput, error) {
		if _, err := d.Inboxes.Get(ctx, in.InboxID); err != nil {
			return nil, storeErr(err, "inbox")
		}
		q := store.ListQuery{InboxID: in.InboxID, Search: in.Search, Limit: in.Limit, Cursor: in.Cursor}
		if in.HasAttachments != "" {
			v := in.HasAttachments == "true"
			q.HasAttachments = &v
		}
		page, err := d.Messages.List(ctx, q)
		if err != nil {
			return nil, storeErr(err, "message")
		}
		out := &listMessagesOutput{Body: MessageList{
			Messages:   make([]MessageSummary, 0, len(page.Messages)),
			NextCursor: page.NextCursor,
		}}
		for i := range page.Messages {
			out.Body.Messages = append(out.Body.Messages, summary(&page.Messages[i]))
		}
		return out, nil
	})
}
