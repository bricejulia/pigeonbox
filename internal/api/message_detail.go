package api

import (
	"context"
	"io"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/mail"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// AttachmentInfo describes a MIME part that is not a text or HTML body.
type AttachmentInfo struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	ContentID   string `json:"contentId,omitempty" doc:"Content-ID without angle brackets, referenced as cid: in HTML"`
	Inline      bool   `json:"inline" doc:"Inline part (e.g. embedded image) rather than an attachment"`
	Size        int64  `json:"size" doc:"Decoded size in bytes"`
}

// MessageDetail is a message with everything needed to display it, except
// the bodies, which have their own endpoints.
type MessageDetail struct {
	MessageSummary
	MessageID    string           `json:"messageId,omitempty" doc:"Message-ID header"`
	EnvelopeFrom string           `json:"envelopeFrom" doc:"SMTP MAIL FROM"`
	EnvelopeRcpt []string         `json:"envelopeRcpt" doc:"SMTP RCPT TO"`
	Headers      []mail.Header    `json:"headers" doc:"Top-level headers in original order"`
	Attachments  []AttachmentInfo `json:"attachments"`
	HasText      bool             `json:"hasText"`
	HasHTML      bool             `json:"hasHtml"`
	Warnings     []string         `json:"warnings" doc:"Recoverable parse problems"`
}

type messageInput struct {
	ID string `path:"id"`
}

type getMessageInput struct {
	ID       string `path:"id"`
	MarkRead bool   `query:"mark_read" default:"true" doc:"Mark the message read (shared state); pass false to peek"`
}

type messageDetailOutput struct{ Body MessageDetail }

// loadMessage returns the message and its raw source.
func loadMessage(ctx context.Context, d Deps, id string) (*store.Message, []byte, error) {
	m, err := d.Messages.Get(ctx, id)
	if err != nil {
		return nil, nil, storeErr(err, "message")
	}
	r, err := d.Blobs.Get(ctx, m.BlobKey)
	if err != nil {
		return nil, nil, storeErr(err, "message source")
	}
	defer func() { _ = r.Close() }()
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, huma.Error500InternalServerError("read message source", err)
	}
	return m, raw, nil
}

func registerMessageDetail(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-message",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/messages/{id}",
		Summary:     "Get a message with headers and attachment list",
		Description: "Opening a message marks it read unless mark_read=false or the caller uses a read-only token.",
		Tags:        []string{"Messages"},
	}, func(ctx context.Context, in *getMessageInput) (*messageDetailOutput, error) {
		m, raw, err := loadMessage(ctx, d, in.ID)
		if err != nil {
			return nil, err
		}
		// Read-only tokens never change state, not even the read flag.
		if in.MarkRead && !m.IsRead && !authz.FromContext(ctx).ReadOnly {
			if err := d.Messages.SetRead(ctx, m.ID, true); err != nil {
				return nil, storeErr(err, "message")
			}
			m.IsRead = true
			d.Events.Publish(events.Event{Kind: events.MessageRead, InboxID: m.InboxID, MessageID: m.ID, IsRead: true})
		}
		p := mail.Parse(raw)
		out := MessageDetail{
			MessageSummary: summary(m),
			MessageID:      m.MessageID,
			EnvelopeFrom:   m.EnvelopeFrom,
			EnvelopeRcpt:   nonNil(m.EnvelopeRcpt),
			Headers:        nonNil(mail.Headers(raw)),
			Attachments:    make([]AttachmentInfo, 0, len(m.Attachments)),
			HasText:        p.Text != "",
			HasHTML:        p.HTML != "",
			Warnings:       nonNil(p.Warnings),
		}
		for _, at := range m.Attachments {
			out.Attachments = append(out.Attachments, AttachmentInfo{
				ID:          at.ID,
				Filename:    at.Filename,
				ContentType: at.ContentType,
				ContentID:   at.ContentID,
				Inline:      at.Inline,
				Size:        at.Size,
			})
		}
		return &messageDetailOutput{Body: out}, nil
	})
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
