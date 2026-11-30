package sqlite

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestMessageInsertGet(t *testing.T) {
	db := openTest(t)
	in := newInbox(t, NewInboxStore(db), "a")
	s := NewMessageStore(db)
	ctx := context.Background()

	sent := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	m := &store.Message{
		InboxID:      in.ID,
		BlobKey:      "blob-1",
		MessageID:    "<abc@example.com>",
		Subject:      "Reset your password",
		From:         []store.Address{{Name: "App", Address: "noreply@app.test"}},
		To:           []store.Address{{Address: "bob@example.com"}},
		EnvelopeFrom: "bounce@app.test",
		EnvelopeRcpt: []string{"bob@example.com"},
		Size:         1234,
		SentAt:       &sent,
		Attachments: []store.Attachment{
			{PartIndex: 2, Filename: "invoice.pdf", ContentType: "application/pdf", Size: 100},
			{PartIndex: 1, ContentID: "logo", Inline: true, Size: 50},
		},
	}
	if err := s.Insert(ctx, m); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != m.Subject || got.From[0].Name != "App" || got.To[0].Address != "bob@example.com" ||
		got.EnvelopeRcpt[0] != "bob@example.com" || !got.SentAt.Equal(sent) || !got.HasAttachments || got.IsRead {
		t.Fatalf("mismatch: %+v", got)
	}
	if got.Cc == nil || len(got.Cc) != 0 {
		t.Fatalf("empty cc should decode to empty slice, got %#v", got.Cc)
	}
	if len(got.Attachments) != 2 || got.Attachments[0].PartIndex != 1 || got.Attachments[1].Filename != "invoice.pdf" ||
		got.Attachments[0].ContentType != "application/octet-stream" || !got.Attachments[0].Inline {
		t.Fatalf("attachments: %+v", got.Attachments)
	}
	if _, err := s.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestMessageListPaginationAndFilters(t *testing.T) {
	db := openTest(t)
	inboxes := NewInboxStore(db)
	a, b := newInbox(t, inboxes, "a"), newInbox(t, inboxes, "b")
	s := NewMessageStore(db)
	ctx := context.Background()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 7 {
		m := &store.Message{
			InboxID:    a.ID,
			BlobKey:    fmt.Sprintf("k%d", i),
			Subject:    fmt.Sprintf("Message %d", i),
			To:         []store.Address{{Address: fmt.Sprintf("user%d@Example.com", i%2)}},
			Size:       1,
			ReceivedAt: base.Add(time.Duration(i/2) * time.Minute), // pairs share a timestamp
		}
		if i == 3 {
			m.Attachments = []store.Attachment{{PartIndex: 1, Size: 1}}
		}
		if err := s.Insert(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Insert(ctx, &store.Message{InboxID: b.ID, BlobKey: "other", Subject: "Message 0", Size: 1}); err != nil {
		t.Fatal(err)
	}

	// Walk all pages of inbox a; expect 7 unique messages, newest first.
	var subjects []string
	seen := map[string]bool{}
	cursor := ""
	for pages := 0; ; pages++ {
		p, err := s.List(ctx, store.ListQuery{InboxID: a.ID, Limit: 3, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Messages {
			if seen[m.ID] {
				t.Fatalf("duplicate %s across pages", m.ID)
			}
			seen[m.ID] = true
			subjects = append(subjects, m.Subject)
		}
		if p.NextCursor == "" {
			break
		}
		cursor = p.NextCursor
		if pages > 5 {
			t.Fatal("pagination does not terminate")
		}
	}
	if len(subjects) != 7 || subjects[0] != "Message 6" || subjects[6] != "Message 0" {
		t.Fatalf("order: %v", subjects)
	}

	count := func(q store.ListQuery) int {
		t.Helper()
		q.InboxID = a.ID
		p, err := s.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		return len(p.Messages)
	}
	if n := count(store.ListQuery{Search: "USER1@example"}); n != 3 {
		t.Errorf("search by recipient (case-insensitive): %d, want 3", n)
	}
	if n := count(store.ListQuery{Search: "message 5"}); n != 1 {
		t.Errorf("search by subject: %d, want 1", n)
	}
	if n := count(store.ListQuery{HasAttachments: ptr(true)}); n != 1 {
		t.Errorf("has attachments: %d, want 1", n)
	}
	if n := count(store.ListQuery{Search: "%"}); n != 0 {
		t.Errorf("search is literal, %% must not match everything: %d", n)
	}

	if _, err := s.List(ctx, store.ListQuery{InboxID: a.ID, Cursor: "garbage!"}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("bad cursor: %v", err)
	}
}

func TestMessageReadDeleteCounts(t *testing.T) {
	db := openTest(t)
	inboxes := NewInboxStore(db)
	a, b := newInbox(t, inboxes, "a"), newInbox(t, inboxes, "b")
	s := NewMessageStore(db)
	ctx := context.Background()

	var ids []string
	for i, inbox := range []string{a.ID, a.ID, a.ID, b.ID} {
		m := &store.Message{InboxID: inbox, BlobKey: fmt.Sprintf("k%d", i), Size: 1}
		if err := s.Insert(ctx, m); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}

	if err := s.SetRead(ctx, ids[0], true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRead(ctx, "missing", true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("set read missing: %v", err)
	}
	counts, err := s.UnreadCounts(ctx, a.ID, b.ID, "empty")
	if err != nil || counts[a.ID] != 2 || counts[b.ID] != 1 || counts["empty"] != 0 {
		t.Fatalf("counts %v err %v", counts, err)
	}

	keys, err := s.Delete(ctx, ids[1], "missing")
	if err != nil || len(keys) != 1 || keys[0] != "k1" {
		t.Fatalf("delete: %v %v", keys, err)
	}
	keys, err = s.DeleteAll(ctx, a.ID)
	if err != nil || len(keys) != 2 {
		t.Fatalf("delete all: %v %v", keys, err)
	}
	if _, err := s.Get(ctx, ids[3]); err != nil {
		t.Fatal("other inbox must be untouched")
	}
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	inboxes, msgs := NewInboxStore(db), NewMessageStore(db)
	in := &store.Inbox{Name: "P", SMTPUsername: "p", SMTPPasswordEnc: []byte{1}}
	other := &store.Inbox{Name: "O", SMTPUsername: "o", SMTPPasswordEnc: []byte{1}}
	_ = inboxes.Create(ctx, in)
	_ = inboxes.Create(ctx, other)
	base := time.UnixMilli(1_700_000_000_000).UTC()
	var ids []string
	for i := range 6 {
		m := &store.Message{InboxID: in.ID, BlobKey: fmt.Sprintf("k%d", i), ReceivedAt: base.Add(time.Duration(i) * time.Hour)}
		if err := msgs.Insert(ctx, m); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	_ = msgs.Insert(ctx, &store.Message{InboxID: other.ID, BlobKey: "ko", ReceivedAt: base})

	if d, _ := msgs.Prune(ctx, in.ID, 0, time.Time{}); len(d) != 0 {
		t.Fatal("no rule must delete nothing")
	}
	// Keep newest 4: messages 0 and 1 go.
	d, err := msgs.Prune(ctx, in.ID, 4, time.Time{})
	got := map[string]bool{}
	for _, x := range d {
		got[x.ID] = true
	}
	if err != nil || len(d) != 2 || !got[ids[0]] || !got[ids[1]] {
		t.Fatalf("count: %+v %v", d, err)
	}
	// Older than message 3: message 2 goes. Count rule (keep 10) adds nothing.
	d, _ = msgs.Prune(ctx, in.ID, 10, base.Add(3*time.Hour))
	if len(d) != 1 || d[0].ID != ids[2] || d[0].BlobKey != "k2" {
		t.Fatalf("ttl: %+v", d)
	}
	// Both rules together; other inbox untouched.
	d, _ = msgs.Prune(ctx, in.ID, 1, base.Add(4*time.Hour))
	if len(d) != 2 {
		t.Fatalf("both: %+v", d)
	}
	page, _ := msgs.List(ctx, store.ListQuery{InboxID: in.ID})
	if len(page.Messages) != 1 || page.Messages[0].ID != ids[5] {
		t.Fatalf("left: %+v", page.Messages)
	}
	if page, _ := msgs.List(ctx, store.ListQuery{InboxID: other.ID}); len(page.Messages) != 1 {
		t.Fatal("other inbox pruned")
	}
}
