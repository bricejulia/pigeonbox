package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

type env struct {
	t       *testing.T
	deps    Deps
	handler http.Handler
	inbox   *store.Inbox
	db      *sqlite.DB
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	d := Deps{
		Inboxes:  sqlite.NewInboxStore(db),
		Messages: sqlite.NewMessageStore(db),
		Blobs:    sqlite.NewBlobStore(db),
		Grants:   sqlite.NewGrantStore(db),
		Users:    sqlite.NewUserStore(db),
		Events:   events.New(),
		Auth:     &auth.Authenticator{Mode: auth.ModeNone},
	}
	box, _ := secret.New(bytes.Repeat([]byte{9}, secret.KeySize))
	d.InboxService = &inbox.Service{Inboxes: d.Inboxes, Box: box}
	d.Limits = &limits.Service{Settings: sqlite.NewSettingsStore(db), Cap: 25 << 20}
	in := &store.Inbox{Name: "Staging", SMTPUsername: "u1", SMTPPasswordEnc: []byte{1}}
	if err := d.Inboxes.Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(mux, d)
	return &env{t: t, deps: d, handler: mux, inbox: in, db: db}
}

// insert stores a message received at base+offset with an empty blob.
func (e *env) insert(m store.Message, offset time.Duration) *store.Message {
	e.t.Helper()
	if m.InboxID == "" {
		m.InboxID = e.inbox.ID
	}
	m.ReceivedAt = time.UnixMilli(1_700_000_000_000).Add(offset).UTC()
	if m.BlobKey == "" {
		m.BlobKey = fmt.Sprintf("blob-%d", offset)
	}
	if err := e.deps.Messages.Insert(context.Background(), &m); err != nil {
		e.t.Fatal(err)
	}
	return &m
}

func (e *env) do(method, path string) *httptest.ResponseRecorder {
	e.t.Helper()
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func (e *env) getJSON(path string, want int, v any) {
	e.t.Helper()
	rec := e.do(http.MethodGet, path)
	if rec.Code != want {
		e.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
	}
	if v != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			e.t.Fatal(err)
		}
	}
}

func TestListMessages(t *testing.T) {
	e := newEnv(t)
	for i := range 5 {
		e.insert(store.Message{
			Subject: fmt.Sprintf("Order #%d", i),
			From:    []store.Address{{Name: "Shop", Address: "shop@example.com"}},
			To:      []store.Address{{Address: fmt.Sprintf("user%d@example.com", i)}},
		}, time.Duration(i)*time.Second)
	}
	e.insert(store.Message{
		Subject:     "Your TICKETS",
		Attachments: []store.Attachment{{PartIndex: 0, Filename: "t.pdf", ContentType: "application/pdf"}},
	}, time.Minute)

	base := "/api/v1/inboxes/" + e.inbox.ID + "/messages"

	var all MessageList
	e.getJSON(base, http.StatusOK, &all)
	if len(all.Messages) != 6 || all.Messages[0].Subject != "Your TICKETS" || all.Messages[5].Subject != "Order #0" {
		t.Fatalf("not newest first: %+v", all.Messages)
	}
	if all.NextCursor != "" {
		t.Fatal("single page must have no cursor")
	}
	if m := all.Messages[1]; m.Cc == nil || m.Bcc == nil || m.From[0].Address != "shop@example.com" {
		t.Fatalf("summary fields: %+v", m)
	}

	t.Run("pagination", func(t *testing.T) {
		var seen []string
		cursor := ""
		for range 10 {
			var page MessageList
			e.getJSON(base+"?limit=4&cursor="+url.QueryEscape(cursor), http.StatusOK, &page)
			for _, m := range page.Messages {
				seen = append(seen, m.ID)
			}
			if cursor = page.NextCursor; cursor == "" {
				break
			}
		}
		if len(seen) != 6 {
			t.Fatalf("paged %d messages", len(seen))
		}
		for i := range seen {
			if seen[i] != all.Messages[i].ID {
				t.Fatalf("page order differs at %d", i)
			}
		}
	})

	t.Run("search case-insensitive", func(t *testing.T) {
		var res MessageList
		e.getJSON(base+"?search=tickets", http.StatusOK, &res)
		if len(res.Messages) != 1 {
			t.Fatalf("subject search: %d", len(res.Messages))
		}
		e.getJSON(base+"?search=USER3@", http.StatusOK, &res)
		if len(res.Messages) != 1 || res.Messages[0].Subject != "Order #3" {
			t.Fatalf("to search: %+v", res.Messages)
		}
	})

	t.Run("has_attachments", func(t *testing.T) {
		var res MessageList
		e.getJSON(base+"?has_attachments=true", http.StatusOK, &res)
		if len(res.Messages) != 1 || !res.Messages[0].HasAttachments {
			t.Fatalf("with: %+v", res.Messages)
		}
		e.getJSON(base+"?has_attachments=false", http.StatusOK, &res)
		if len(res.Messages) != 5 {
			t.Fatalf("without: %d", len(res.Messages))
		}
	})

	t.Run("errors", func(t *testing.T) {
		e.getJSON("/api/v1/inboxes/nope/messages", http.StatusNotFound, nil)
		e.getJSON(base+"?cursor=garbage", http.StatusBadRequest, nil)
		e.getJSON(base+"?limit=500", http.StatusUnprocessableEntity, nil)
		e.getJSON(base+"?has_attachments=maybe", http.StatusUnprocessableEntity, nil)
	})
}
