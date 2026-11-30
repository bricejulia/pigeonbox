package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestEveryOperationHasPermission(t *testing.T) {
	spec := New(http.NewServeMux(), Deps{}).OpenAPI()
	seen := map[string]bool{}
	for path, item := range spec.Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			if _, ok := permissions[op.OperationID]; !ok {
				t.Errorf("%s %s: operation %q missing from the permissions table", op.Method, path, op.OperationID)
			}
			seen[op.OperationID] = true
		}
	}
	// Hidden operations (probes) are not in the spec; the runtime check in
	// authorize covers them (TestHealthz, TestReadyz).
	hidden := map[string]bool{"healthz": true, "readyz": true}
	for id := range permissions {
		if !seen[id] && !hidden[id] {
			t.Errorf("permissions lists unknown operation %q", id)
		}
	}
}

// accessEnv: Staging (viewer V, manager M) and Other (nobody); outsider O.
type accessEnv struct {
	*env
	other               *store.Inbox
	viewer, manager, ou *http.Cookie
	stagingMsg, otherMs *store.Message
}

func newAccessEnv(t *testing.T) *accessEnv {
	t.Helper()
	e, a, _ := oidcEnv(t)
	users, grants := a.Sessions.Users, e.deps.Grants
	other := &store.Inbox{Name: "Other", SMTPUsername: "u2", SMTPPasswordEnc: []byte{1}}
	if err := e.deps.Inboxes.Create(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	cookie := func(email string, role store.InboxRole) *http.Cookie {
		u := &store.User{Email: email, Active: true}
		if err := users.Create(t.Context(), u); err != nil {
			t.Fatal(err)
		}
		if role != "" {
			if err := grants.Set(t.Context(), &store.Grant{InboxID: e.inbox.ID, UserID: u.ID, Role: role}); err != nil {
				t.Fatal(err)
			}
		}
		tok, exp, _ := a.Sessions.Create(t.Context(), u.ID)
		c := a.SessionCookie(tok, exp)
		return &c
	}
	ae := &accessEnv{
		env: e, other: other,
		viewer: cookie("v@x.test", store.InboxViewer), manager: cookie("m@x.test", store.InboxManager), ou: cookie("o@x.test", ""),
	}
	ae.stagingMsg = e.deliver(readFixture(t, "plain.eml"))
	e.inbox = other
	ae.otherMs = e.deliver(readFixture(t, "plain.eml"))
	return ae
}

func (ae *accessEnv) inboxNames(c *http.Cookie) map[string]string {
	rec := ae.withCookie(http.MethodGet, "/api/v1/inboxes", c)
	var l InboxList
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	out := map[string]string{}
	for _, in := range l.Inboxes {
		out[in.Name] = in.Role
	}
	return out
}

func TestAccessControl(t *testing.T) {
	ae := newAccessEnv(t)
	staging := ae.stagingMsg.InboxID

	if got := ae.inboxNames(ae.viewer); len(got) != 1 || got["Staging"] != "viewer" {
		t.Fatalf("viewer inboxes: %v", got)
	}
	if got := ae.inboxNames(ae.manager); len(got) != 1 || got["Staging"] != "manager" {
		t.Fatalf("manager inboxes: %v", got)
	}
	if got := ae.inboxNames(ae.ou); len(got) != 0 {
		t.Fatalf("outsider inboxes: %v", got)
	}

	for _, tc := range []struct {
		name, method, path string
		c                  *http.Cookie
		want               int
	}{
		{"viewer lists staging", "GET", "/api/v1/inboxes/" + staging + "/messages", ae.viewer, 200},
		{"viewer reads msg", "GET", "/api/v1/messages/" + ae.stagingMsg.ID, ae.viewer, 200},
		{"viewer raw", "GET", "/api/v1/messages/" + ae.stagingMsg.ID + "/raw", ae.viewer, 200},
		{"viewer cannot delete", "DELETE", "/api/v1/messages/" + ae.stagingMsg.ID, ae.viewer, 403},
		{"viewer cannot clear", "DELETE", "/api/v1/inboxes/" + staging + "/messages", ae.viewer, 403},
		{"other inbox hidden", "GET", "/api/v1/inboxes/" + ae.other.ID + "/messages", ae.viewer, 404},
		{"other msg hidden", "GET", "/api/v1/messages/" + ae.otherMs.ID, ae.manager, 404},
		{"other msg html hidden", "GET", "/api/v1/messages/" + ae.otherMs.ID + "/html", ae.manager, 404},
		{"same 404 as missing", "GET", "/api/v1/messages/does-not-exist", ae.manager, 404},
		{"outsider", "GET", "/api/v1/inboxes/" + staging + "/messages", ae.ou, 404},
		{"manager deletes", "DELETE", "/api/v1/messages/" + ae.stagingMsg.ID, ae.manager, 204},
	} {
		if rec := ae.withCookie(tc.method, tc.path, tc.c); rec.Code != tc.want {
			t.Errorf("%s: %d want %d (%s)", tc.name, rec.Code, tc.want, rec.Body)
		}
	}
}

func TestEventStreamFilteredByAccess(t *testing.T) {
	ae := newAccessEnv(t)
	srv := httptest.NewServer(ae.handler)
	t.Cleanup(srv.Close)

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/v1/events", nil)
	req.AddCookie(ae.viewer)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "event: ") || strings.HasPrefix(l, "data: ") {
				lines <- l
			}
		}
	}()
	next := func() (string, bool) {
		select {
		case l, ok := <-lines:
			return l, ok
		case <-time.After(2 * time.Second):
			t.Fatal("timeout")
			return "", false
		}
	}
	if ev, _ := next(); ev != "event: ready" {
		t.Fatalf("first: %s", ev)
	}
	next() // ready data
	bus := ae.deps.Events
	bus.Publish(events.Event{Kind: events.MessageDeleted, InboxID: ae.other.ID, MessageID: "hidden"})
	bus.Publish(events.Event{Kind: events.MessageDeleted, InboxID: ae.stagingMsg.InboxID, MessageID: "visible"})
	ev, _ := next()
	data, _ := next()
	if ev != "event: message.deleted" || !strings.Contains(data, `"visible"`) {
		t.Fatalf("expected only the staging event, got %s %s", ev, data)
	}
	// Another user's access change is ignored; the viewer's own closes the stream.
	bus.Publish(events.Event{Kind: events.AccessChanged, UserID: "someone-else"})
	u, _ := ae.deps.Auth.Sessions.Users.GetByEmail(t.Context(), "v@x.test")
	bus.Publish(events.Event{Kind: events.AccessChanged, UserID: u.ID})
	if ev, ok := next(); ok {
		t.Fatalf("stream should close, got %s", ev)
	}
}
