package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/mail"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// deliver stores raw like the SMTP server does and returns the message.
func (e *env) deliver(raw []byte) *store.Message {
	e.t.Helper()
	p := mail.Parse(raw)
	m := store.Message{
		InboxID:      e.inbox.ID,
		MessageID:    p.MessageID,
		Subject:      p.Subject,
		From:         p.From,
		To:           p.To,
		Cc:           p.Cc,
		Bcc:          p.Bcc,
		SentAt:       p.Date,
		EnvelopeFrom: "bounce@app.test",
		EnvelopeRcpt: []string{"bob@example.com"},
		Size:         int64(len(raw)),
	}
	m.BlobKey = fmt.Sprintf("raw-%d", time.Now().UnixNano())
	for _, part := range p.Parts {
		m.Attachments = append(m.Attachments, store.Attachment{
			PartIndex: part.Index, Filename: part.Filename, ContentType: part.ContentType,
			ContentID: part.ContentID, Inline: part.Inline, Size: part.Size,
		})
	}
	ctx := context.Background()
	if err := e.deps.Blobs.Put(ctx, m.BlobKey, bytes.NewReader(raw)); err != nil {
		e.t.Fatal(err)
	}
	if err := e.deps.Messages.Insert(ctx, &m); err != nil {
		e.t.Fatal(err)
	}
	return &m
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../mail/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGetMessage(t *testing.T) {
	e := newEnv(t)
	m := e.deliver(readFixture(t, "tickets.eml"))

	var got MessageDetail
	e.getJSON("/api/v1/messages/"+m.ID, http.StatusOK, &got)

	if got.ID != m.ID || got.Subject != "Vos billets pour Jazz à Vienne 🎷" || got.MessageID != "<tickets@app.test>" {
		t.Fatalf("summary: %+v", got.MessageSummary)
	}
	if len(got.To) != 2 || len(got.Cc) != 1 || got.EnvelopeFrom != "bounce@app.test" || len(got.EnvelopeRcpt) != 1 {
		t.Fatalf("recipients: %+v", got)
	}
	wantOrder := []string{"From", "To", "Cc", "Subject", "Date", "Message-ID", "MIME-Version", "Content-Type"}
	if len(got.Headers) != len(wantOrder) {
		t.Fatalf("headers: %+v", got.Headers)
	}
	for i, name := range wantOrder {
		if got.Headers[i].Name != name {
			t.Fatalf("header %d = %s, want %s", i, got.Headers[i].Name, name)
		}
	}
	if !got.HasText || !got.HasHTML || !got.HasAttachments {
		t.Fatalf("flags: text=%v html=%v att=%v", got.HasText, got.HasHTML, got.HasAttachments)
	}
	if len(got.Attachments) == 0 || got.Attachments[0].ID == "" {
		t.Fatalf("attachments: %+v", got.Attachments)
	}
	var inline, file bool
	for _, a := range got.Attachments {
		inline = inline || (a.Inline && a.ContentID != "")
		file = file || (!a.Inline && a.Filename != "")
	}
	if !inline || !file {
		t.Fatalf("expected an inline cid part and a file attachment: %+v", got.Attachments)
	}

	e.getJSON("/api/v1/messages/missing", http.StatusNotFound, nil)
}

func TestGetMessageMalformed(t *testing.T) {
	e := newEnv(t)
	m := e.deliver(readFixture(t, "malformed.eml"))
	var got MessageDetail
	e.getJSON("/api/v1/messages/"+m.ID, http.StatusOK, &got)
	if got.Warnings == nil || got.Headers == nil || got.Attachments == nil {
		t.Fatalf("arrays must be non-null: %+v", got)
	}
}
