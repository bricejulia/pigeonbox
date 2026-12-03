package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/mail"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// maxBodyChars caps each returned body so one huge email cannot flood the
// agent's context.
const maxBodyChars = 50_000

// pollInterval is how often wait_for_message rechecks storage, in addition
// to live events (covers dropped subscriptions and other replicas).
var pollInterval = 2 * time.Second

type tools struct {
	d      Deps
	access *authz.Access
}

func registerTools(s *sdk.Server, t *tools) {
	readOnly := &sdk.ToolAnnotations{ReadOnlyHint: true}
	sdk.AddTool(s, &sdk.Tool{
		Name:        "list_inboxes",
		Description: "List the inboxes you can read, with unread counts.",
		Annotations: readOnly,
	}, t.listInboxes)
	sdk.AddTool(s, &sdk.Tool{
		Name:        "list_messages",
		Description: "List messages of an inbox, newest first. Bodies are not included: use get_message.",
		Annotations: readOnly,
	}, t.listMessages)
	sdk.AddTool(s, &sdk.Tool{
		Name: "get_message",
		Description: "Read a message: addresses, headers, body, attachment list and the http(s) links it contains " +
			"(links of the HTML body first). Does not mark the message read.",
		Annotations: readOnly,
	}, t.getMessage)
	sdk.AddTool(s, &sdk.Tool{
		Name: "wait_for_message",
		Description: "Wait until an inbox receives a message matching the filters (case-insensitive substrings) " +
			"and return it. Considers messages received after received_after (default: now), so call it right " +
			"before or after triggering the email. Fails when nothing matches within timeout_seconds.",
		Annotations: readOnly,
	}, t.waitForMessage)
}

var (
	errInboxNotFound   = errors.New("inbox not found")
	errMessageNotFound = errors.New("message not found")
)

// inbox checks the caller can view id. Inboxes without access look missing,
// as in the REST API, so their IDs leak nothing.
func (t *tools) inbox(ctx context.Context, id string) error {
	if !t.access.Can(id, authz.View) {
		return errInboxNotFound
	}
	if _, err := t.d.Inboxes.Get(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errInboxNotFound
		}
		return err
	}
	return nil
}

// Inbox is an inbox the caller can read.
type Inbox struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role" jsonschema:"your role: viewer or manager"`
	UnreadCount int    `json:"unreadCount"`
}

type listInboxesOutput struct {
	Inboxes []Inbox `json:"inboxes"`
}

func (t *tools) listInboxes(ctx context.Context, _ *sdk.CallToolRequest, _ struct{}) (*sdk.CallToolResult, listInboxesOutput, error) {
	out := listInboxesOutput{Inboxes: []Inbox{}}
	list, err := t.d.Inboxes.List(ctx)
	if err != nil {
		return nil, out, err
	}
	var ids []string
	for _, in := range list {
		if t.access.Can(in.ID, authz.View) {
			ids = append(ids, in.ID)
			out.Inboxes = append(out.Inboxes, Inbox{ID: in.ID, Name: in.Name, Role: string(t.access.Role(in.ID))})
		}
	}
	if len(ids) == 0 {
		return nil, out, nil
	}
	unread, err := t.d.Messages.UnreadCounts(ctx, ids...)
	if err != nil {
		return nil, out, err
	}
	for i := range out.Inboxes {
		out.Inboxes[i].UnreadCount = unread[out.Inboxes[i].ID]
	}
	return nil, out, nil
}

// Message is a message without its bodies.
type Message struct {
	ID             string          `json:"id"`
	InboxID        string          `json:"inboxId"`
	Subject        string          `json:"subject"`
	From           []store.Address `json:"from"`
	To             []store.Address `json:"to"`
	Cc             []store.Address `json:"cc,omitempty"`
	Bcc            []store.Address `json:"bcc,omitempty" jsonschema:"envelope recipients absent from To and Cc"`
	HasAttachments bool            `json:"hasAttachments"`
	IsRead         bool            `json:"isRead"`
	ReceivedAt     time.Time       `json:"receivedAt"`
}

func summary(m *store.Message) Message {
	return Message{
		ID: m.ID, InboxID: m.InboxID, Subject: m.Subject,
		From: nonNil(m.From), To: nonNil(m.To), Cc: m.Cc, Bcc: m.Bcc,
		HasAttachments: m.HasAttachments, IsRead: m.IsRead, ReceivedAt: m.ReceivedAt,
	}
}

type listMessagesInput struct {
	InboxID        string `json:"inbox_id"`
	Search         string `json:"search,omitempty" jsonschema:"case-insensitive substring of subject, from, to or cc"`
	HasAttachments *bool  `json:"has_attachments,omitempty"`
	Limit          int    `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 20)"`
	Cursor         string `json:"cursor,omitempty" jsonschema:"nextCursor of the previous page"`
}

type listMessagesOutput struct {
	Messages   []Message `json:"messages"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

func (t *tools) listMessages(ctx context.Context, _ *sdk.CallToolRequest, in listMessagesInput) (*sdk.CallToolResult, listMessagesOutput, error) {
	out := listMessagesOutput{Messages: []Message{}}
	if err := t.inbox(ctx, in.InboxID); err != nil {
		return nil, out, err
	}
	if len(in.Search) > 200 {
		return nil, out, errors.New("search is limited to 200 characters")
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 100)
	page, err := t.d.Messages.List(ctx, store.ListQuery{
		InboxID: in.InboxID, Search: in.Search, HasAttachments: in.HasAttachments, Limit: limit, Cursor: in.Cursor,
	})
	if err != nil {
		return nil, out, err
	}
	for i := range page.Messages {
		out.Messages = append(out.Messages, summary(&page.Messages[i]))
	}
	out.NextCursor = page.NextCursor
	return nil, out, nil
}

type getMessageInput struct {
	ID     string `json:"id"`
	Format string `json:"format,omitempty" jsonschema:"body to return: text (default), html or both"`
}

// Attachment is a non-body MIME part.
type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Inline      bool   `json:"inline"`
	Size        int64  `json:"size"`
}

// MessageDetail is a message with its body and links.
type MessageDetail struct {
	Message
	MessageID    string        `json:"messageId,omitempty" jsonschema:"Message-ID header"`
	EnvelopeFrom string        `json:"envelopeFrom" jsonschema:"SMTP MAIL FROM"`
	EnvelopeRcpt []string      `json:"envelopeRcpt" jsonschema:"SMTP RCPT TO"`
	Headers      []mail.Header `json:"headers"`
	Text         string        `json:"text,omitempty"`
	HTML         string        `json:"html,omitempty"`
	Truncated    bool          `json:"truncated,omitempty" jsonschema:"a body was cut to 50000 characters"`
	Links        []string      `json:"links" jsonschema:"http(s) URLs of the message, HTML links first"`
	Attachments  []Attachment  `json:"attachments"`
}

func (t *tools) getMessage(ctx context.Context, _ *sdk.CallToolRequest, in getMessageInput) (*sdk.CallToolResult, MessageDetail, error) {
	var out MessageDetail
	format := in.Format
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "html" && format != "both" {
		return nil, out, errors.New("format must be text, html or both")
	}
	m, err := t.d.Messages.Get(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !t.access.Can(m.InboxID, authz.View)) {
		return nil, out, errMessageNotFound
	}
	if err != nil {
		return nil, out, err
	}
	raw, err := t.raw(ctx, m)
	if err != nil {
		return nil, out, err
	}
	p := mail.Parse(raw)
	out = MessageDetail{
		Message:      summary(m),
		MessageID:    m.MessageID,
		EnvelopeFrom: m.EnvelopeFrom,
		EnvelopeRcpt: nonNil(m.EnvelopeRcpt),
		Headers:      nonNil(mail.Headers(raw)),
		Links:        nonNil(mail.Links(p.Text, p.HTML)),
		Attachments:  []Attachment{},
	}
	if format != "html" {
		out.Text = truncate(p.Text, &out.Truncated)
	}
	if format != "text" {
		out.HTML = truncate(p.HTML, &out.Truncated)
	}
	for _, at := range m.Attachments {
		out.Attachments = append(out.Attachments, Attachment{
			Filename: at.Filename, ContentType: at.ContentType, Inline: at.Inline, Size: at.Size,
		})
	}
	return nil, out, nil
}

func (t *tools) raw(ctx context.Context, m *store.Message) ([]byte, error) {
	r, err := t.d.Blobs.Get(ctx, m.BlobKey)
	if err != nil {
		return nil, fmt.Errorf("message source: %w", err)
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

func truncate(s string, truncated *bool) string {
	if len(s) <= maxBodyChars {
		return s
	}
	*truncated = true
	// Cut on a rune boundary.
	return strings.ToValidUTF8(s[:maxBodyChars], "")
}

type waitInput struct {
	InboxID         string `json:"inbox_id"`
	SubjectContains string `json:"subject_contains,omitempty"`
	FromContains    string `json:"from_contains,omitempty" jsonschema:"matches From and the SMTP sender"`
	ToContains      string `json:"to_contains,omitempty" jsonschema:"matches To, Cc, Bcc and SMTP recipients"`
	ReceivedAfter   string `json:"received_after,omitempty" jsonschema:"RFC 3339 time; default now"`
	TimeoutSeconds  int    `json:"timeout_seconds,omitempty" jsonschema:"default 30, max 120"`
}

type waitOutput struct {
	Message Message `json:"message"`
}

func (t *tools) waitForMessage(ctx context.Context, _ *sdk.CallToolRequest, in waitInput) (*sdk.CallToolResult, waitOutput, error) {
	var out waitOutput
	if err := t.inbox(ctx, in.InboxID); err != nil {
		return nil, out, err
	}
	after := time.Now()
	if in.ReceivedAfter != "" {
		var err error
		if after, err = time.Parse(time.RFC3339, in.ReceivedAfter); err != nil {
			return nil, out, errors.New("received_after must be an RFC 3339 time, e.g. 2026-01-02T15:04:05Z")
		}
	}
	timeout := time.Duration(in.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	timeout = min(timeout, t.d.MaxWait)
	match := in.matcher(after)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Subscribe before scanning storage so a message arriving in between is
	// not missed.
	var live <-chan events.Event
	if t.d.Events != nil {
		live = t.d.Events.Subscribe(ctx, func(e events.Event) bool {
			return e.Kind == events.MessageCreated && e.InboxID == in.InboxID && e.Message != nil
		})
	}
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		m, err := t.newest(ctx, in.InboxID, after, match)
		if err != nil && ctx.Err() == nil {
			return nil, out, err
		}
		if m == nil {
			m, err = await(ctx, &live, tick.C, match)
		}
		if m != nil {
			out.Message = summary(m)
			return nil, out, nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, out, fmt.Errorf("no matching message within %s", timeout)
		}
		if err != nil {
			return nil, out, err
		}
	}
}

// await returns the first live message that matches, or nil at the next
// poll tick, or ctx's error. A closed live channel (subscriber dropped or bus
// closed) is set to nil so polling takes over.
func await(ctx context.Context, live *<-chan events.Event, tick <-chan time.Time, match func(*store.Message) bool) (*store.Message, error) {
	for {
		select {
		case e, ok := <-*live:
			if !ok {
				*live = nil
				continue
			}
			if match(e.Message) {
				return e.Message, nil
			}
		case <-tick:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// newest returns the newest stored message of inboxID received after after
// that matches, or nil.
func (t *tools) newest(ctx context.Context, inboxID string, after time.Time, match func(*store.Message) bool) (*store.Message, error) {
	cursor := ""
	for {
		page, err := t.d.Messages.List(ctx, store.ListQuery{InboxID: inboxID, Limit: 200, Cursor: cursor})
		if err != nil {
			return nil, err
		}
		for i := range page.Messages {
			m := &page.Messages[i]
			if !m.ReceivedAt.After(after) {
				return nil, nil
			}
			if match(m) {
				return m, nil
			}
		}
		if page.NextCursor == "" {
			return nil, nil
		}
		cursor = page.NextCursor
	}
}

func (in waitInput) matcher(after time.Time) func(*store.Message) bool {
	return func(m *store.Message) bool {
		if !m.ReceivedAt.After(after) {
			return false
		}
		if !contains(in.SubjectContains, m.Subject) {
			return false
		}
		if !contains(in.FromContains, m.EnvelopeFrom, addresses(m.From)...) {
			return false
		}
		rcpt := append(addresses(m.To), addresses(m.Cc)...)
		rcpt = append(rcpt, addresses(m.Bcc)...)
		return contains(in.ToContains, "", append(rcpt, m.EnvelopeRcpt...)...)
	}
}

// contains reports whether needle is empty or a case-insensitive substring
// of any value.
func contains(needle, first string, rest ...string) bool {
	if needle == "" {
		return true
	}
	needle = strings.ToLower(needle)
	for _, v := range append([]string{first}, rest...) {
		if strings.Contains(strings.ToLower(v), needle) {
			return true
		}
	}
	return false
}

func addresses(list []store.Address) []string {
	out := make([]string, 0, 2*len(list))
	for _, a := range list {
		out = append(out, a.Name, a.Address)
	}
	return out
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
