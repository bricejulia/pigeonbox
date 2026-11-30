package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func (e *env) send(method, path, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *env) unread() map[string]int {
	e.t.Helper()
	var list InboxList
	e.getJSON("/api/v1/inboxes", http.StatusOK, &list)
	out := map[string]int{}
	for _, in := range list.Inboxes {
		out[in.Name] = in.UnreadCount
	}
	return out
}

func TestReadState(t *testing.T) {
	e := newEnv(t)
	m := e.deliver(readFixture(t, "plain.eml"))
	e.deliver(readFixture(t, "tickets.eml"))

	if got := e.unread(); got["Staging"] != 2 {
		t.Fatalf("unread before: %v", got)
	}

	var peek MessageDetail
	e.getJSON("/api/v1/messages/"+m.ID+"?mark_read=false", http.StatusOK, &peek)
	if peek.IsRead || e.unread()["Staging"] != 2 {
		t.Fatal("peek must not mark read")
	}

	var opened MessageDetail
	e.getJSON("/api/v1/messages/"+m.ID, http.StatusOK, &opened)
	if !opened.IsRead || e.unread()["Staging"] != 1 {
		t.Fatalf("opening must mark read: %v %v", opened.IsRead, e.unread())
	}

	if rec := e.send(http.MethodPut, "/api/v1/messages/"+m.ID+"/read", `{"isRead":false}`); rec.Code != http.StatusNoContent {
		t.Fatalf("mark unread: %d %s", rec.Code, rec.Body)
	}
	if e.unread()["Staging"] != 2 {
		t.Fatal("mark unread not applied")
	}
	if rec := e.send(http.MethodPut, "/api/v1/messages/nope/read", `{"isRead":true}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown: %d", rec.Code)
	}
}

func TestDeleteMessages(t *testing.T) {
	e := newEnv(t)
	other := &store.Inbox{Name: "Other", SMTPUsername: "u2", SMTPPasswordEnc: []byte{1}}
	if err := e.deps.Inboxes.Create(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	a := e.deliver(readFixture(t, "plain.eml"))
	e.deliver(readFixture(t, "tickets.eml"))
	e.inbox = other
	keep := e.deliver(readFixture(t, "html-no-date.eml"))

	if rec := e.do(http.MethodDelete, "/api/v1/messages/"+a.ID); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if _, err := e.deps.Blobs.Get(t.Context(), a.BlobKey); err == nil {
		t.Fatal("blob not deleted")
	}
	if rec := e.do(http.MethodDelete, "/api/v1/messages/"+a.ID); rec.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", rec.Code)
	}
	e.getJSON("/api/v1/messages/"+a.ID, http.StatusNotFound, nil)

	staging := a.InboxID
	if rec := e.do(http.MethodDelete, "/api/v1/inboxes/"+staging+"/messages"); rec.Code != http.StatusNoContent {
		t.Fatalf("delete all: %d", rec.Code)
	}
	var list MessageList
	e.getJSON("/api/v1/inboxes/"+staging+"/messages", http.StatusOK, &list)
	if len(list.Messages) != 0 {
		t.Fatalf("inbox not emptied: %d", len(list.Messages))
	}
	e.getJSON("/api/v1/messages/"+keep.ID+"?mark_read=false", http.StatusOK, nil)
	if rec := e.do(http.MethodDelete, "/api/v1/inboxes/nope/messages"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown inbox: %d", rec.Code)
	}
}
