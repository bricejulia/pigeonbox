package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/mail"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

// env: Alice views Staging; Other is not hers.
type env struct {
	t              *testing.T
	d              Deps
	srv            *httptest.Server
	staging, other *store.Inbox
	authn          *auth.Authenticator
	alice          *store.User
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	users := sqlite.NewUserStore(db)
	authn := &auth.Authenticator{
		Mode:     auth.ModeOIDC,
		Sessions: &auth.Sessions{Store: sqlite.NewSessionStore(db), Users: users},
		Tokens:   &auth.Tokens{Store: sqlite.NewTokenStore(db), Users: users},
	}
	e := &env{t: t, authn: authn, d: Deps{
		Version:  "test",
		Inboxes:  sqlite.NewInboxStore(db),
		Messages: sqlite.NewMessageStore(db),
		Blobs:    sqlite.NewBlobStore(db),
		Grants:   sqlite.NewGrantStore(db),
		Auth:     authn,
		Events:   events.New(),
	}}
	e.staging = &store.Inbox{Name: "Staging", SMTPUsername: "u1", SMTPPasswordEnc: []byte{1}}
	e.other = &store.Inbox{Name: "Other", SMTPUsername: "u2", SMTPPasswordEnc: []byte{1}}
	for _, in := range []*store.Inbox{e.staging, e.other} {
		if err := e.d.Inboxes.Create(t.Context(), in); err != nil {
			t.Fatal(err)
		}
	}
	e.alice = &store.User{Email: "alice@x.test", Active: true}
	if err := users.Create(t.Context(), e.alice); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Grants.Set(t.Context(), &store.Grant{InboxID: e.staging.ID, UserID: e.alice.ID, Role: store.InboxViewer}); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(Handler(e.d))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) token(tok *store.APIToken) string {
	e.t.Helper()
	tok.UserID = e.alice.ID
	tok.Name = fmt.Sprintf("t%d", time.Now().UnixNano())
	secret, err := e.authn.Tokens.Issue(e.t.Context(), tok)
	if err != nil {
		e.t.Fatal(err)
	}
	return secret
}

// deliver stores a message in inbox like the SMTP server does, publishing
// the event when publish is set.
func (e *env) deliver(in *store.Inbox, subject, to, body string, publish bool) *store.Message {
	e.t.Helper()
	raw := []byte("From: App <noreply@app.test>\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nContent-Type: text/html\r\n\r\n" + body)
	p := mail.Parse(raw)
	m := &store.Message{
		InboxID: in.ID, Subject: p.Subject, From: p.From, To: p.To,
		EnvelopeFrom: "bounce@app.test", EnvelopeRcpt: []string{to},
		Size: int64(len(raw)), BlobKey: fmt.Sprintf("raw-%d", time.Now().UnixNano()),
	}
	if err := e.d.Blobs.Put(e.t.Context(), m.BlobKey, bytes.NewReader(raw)); err != nil {
		e.t.Fatal(err)
	}
	if err := e.d.Messages.Insert(e.t.Context(), m); err != nil {
		e.t.Fatal(err)
	}
	if publish {
		e.d.Events.Publish(events.Event{Kind: events.MessageCreated, InboxID: in.ID, MessageID: m.ID, Message: m})
	}
	return m
}

type bearer struct{ secret string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.secret)
	return http.DefaultTransport.RoundTrip(r)
}

func (e *env) client(secret string) *sdk.ClientSession {
	e.t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(e.t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   e.srv.URL,
		HTTPClient: &http.Client{Transport: bearer{secret}},
	}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// call runs a tool and decodes its structured output into out. It returns
// the tool error text, if any.
func call(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		var msgs []string
		for _, c := range res.Content {
			if tc, ok := c.(*sdk.TextContent); ok {
				msgs = append(msgs, tc.Text)
			}
		}
		return strings.Join(msgs, " ")
	}
	if out != nil {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
	return ""
}

func TestAuthentication(t *testing.T) {
	e := newEnv(t)
	post := func(set func(*http.Request)) (int, string) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, e.srv.URL,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		set(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode, res.Header.Get("WWW-Authenticate")
	}
	if code, challenge := post(func(*http.Request) {}); code != http.StatusUnauthorized || challenge == "" {
		t.Fatalf("anonymous: %d %q", code, challenge)
	}
	if code, _ := post(func(r *http.Request) { r.Header.Set("Authorization", "Bearer pbx_nope") }); code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", code)
	}
	sess, exp, err := e.authn.Sessions.Create(t.Context(), e.alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	cookie := e.authn.SessionCookie(sess, exp)
	if code, _ := post(func(r *http.Request) { r.AddCookie(&cookie) }); code != http.StatusUnauthorized {
		t.Fatalf("session cookie must be refused: %d", code)
	}
}

func TestAccess(t *testing.T) {
	e := newEnv(t)
	mine := e.deliver(e.staging, "Welcome", "bob@x.test", `<a href="https://app.test/verify?t=1">Verify</a>`, false)
	theirs := e.deliver(e.other, "Secret", "eve@x.test", "hidden", false)
	cs := e.client(e.token(&store.APIToken{}))

	var inboxes listInboxesOutput
	if msg := call(t, cs, "list_inboxes", nil, &inboxes); msg != "" {
		t.Fatal(msg)
	}
	if len(inboxes.Inboxes) != 1 || inboxes.Inboxes[0].Name != "Staging" || inboxes.Inboxes[0].Role != "viewer" || inboxes.Inboxes[0].UnreadCount != 1 {
		t.Fatalf("inboxes: %+v", inboxes)
	}

	var list listMessagesOutput
	if msg := call(t, cs, "list_messages", map[string]any{"inbox_id": e.staging.ID}, &list); msg != "" || len(list.Messages) != 1 {
		t.Fatalf("list: %q %+v", msg, list)
	}
	if msg := call(t, cs, "list_messages", map[string]any{"inbox_id": e.other.ID}, nil); msg != errInboxNotFound.Error() {
		t.Fatalf("other inbox: %q", msg)
	}

	var got MessageDetail
	if msg := call(t, cs, "get_message", map[string]any{"id": mine.ID, "format": "both"}, &got); msg != "" {
		t.Fatal(msg)
	}
	if got.Subject != "Welcome" || got.HTML == "" || len(got.Links) != 1 || got.Links[0] != "https://app.test/verify?t=1" {
		t.Fatalf("message: %+v", got)
	}
	// Reading through MCP never changes shared state.
	if m, _ := e.d.Messages.Get(t.Context(), mine.ID); m.IsRead {
		t.Fatal("get_message marked the message read")
	}
	for _, id := range []string{theirs.ID, "missing"} {
		if msg := call(t, cs, "get_message", map[string]any{"id": id}, nil); msg != errMessageNotFound.Error() {
			t.Fatalf("get %s: %q", id, msg)
		}
	}

	// A token scoped to Other sees nothing, even though Alice owns it.
	scoped := e.client(e.token(&store.APIToken{InboxIDs: []string{e.other.ID}, ReadOnly: true}))
	if msg := call(t, scoped, "list_inboxes", nil, &inboxes); msg != "" || len(inboxes.Inboxes) != 0 {
		t.Fatalf("scoped: %q %+v", msg, inboxes)
	}
}

func TestWaitForMessage(t *testing.T) {
	old := pollInterval
	pollInterval = time.Hour // prove live events wake the wait
	t.Cleanup(func() { pollInterval = old })

	e := newEnv(t)
	cs := e.client(e.token(&store.APIToken{ReadOnly: true}))
	start := time.Now().Add(-time.Second).UTC().Format(time.RFC3339)

	t.Run("already received", func(t *testing.T) {
		m := e.deliver(e.staging, "Reset your password", "bob@x.test", "x", false)
		var out waitOutput
		args := map[string]any{"inbox_id": e.staging.ID, "subject_contains": "RESET", "received_after": start}
		if msg := call(t, cs, "wait_for_message", args, &out); msg != "" || out.Message.ID != m.ID {
			t.Fatalf("%q %+v", msg, out)
		}
	})

	t.Run("arrives while waiting", func(t *testing.T) {
		done := make(chan waitOutput, 1)
		go func() {
			var out waitOutput
			if msg := call(t, cs, "wait_for_message", map[string]any{
				"inbox_id": e.staging.ID, "to_contains": "carol@", "timeout_seconds": 10,
			}, &out); msg != "" {
				t.Error(msg)
			}
			done <- out
		}()
		time.Sleep(300 * time.Millisecond)
		e.deliver(e.staging, "Not this one", "dave@x.test", "x", true)
		want := e.deliver(e.staging, "Welcome Carol", "carol@x.test", "x", true)
		select {
		case out := <-done:
			if out.Message.ID != want.ID {
				t.Fatalf("got %+v", out)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("wait did not return")
		}
	})

	t.Run("times out", func(t *testing.T) {
		args := map[string]any{"inbox_id": e.staging.ID, "subject_contains": "never", "timeout_seconds": 1}
		if msg := call(t, cs, "wait_for_message", args, nil); !strings.Contains(msg, "no matching message within 1s") {
			t.Fatalf("%q", msg)
		}
	})

	t.Run("bad input", func(t *testing.T) {
		if msg := call(t, cs, "wait_for_message", map[string]any{"inbox_id": e.other.ID}, nil); msg != errInboxNotFound.Error() {
			t.Fatalf("%q", msg)
		}
		args := map[string]any{"inbox_id": e.staging.ID, "received_after": "yesterday"}
		if msg := call(t, cs, "wait_for_message", args, nil); !strings.Contains(msg, "RFC 3339") {
			t.Fatalf("%q", msg)
		}
	})
}

// TestDevModeNeedsNoToken: with auth=none (local stacks) the endpoint works
// without a token and sees every inbox.
func TestDevModeNeedsNoToken(t *testing.T) {
	e := newEnv(t)
	d := e.d
	d.Auth = &auth.Authenticator{Mode: auth.ModeNone}
	srv := httptest.NewServer(Handler(d))
	t.Cleanup(srv.Close)
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: srv.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	var out listInboxesOutput
	if msg := call(t, cs, "list_inboxes", nil, &out); msg != "" || len(out.Inboxes) != 2 {
		t.Fatalf("%q %+v", msg, out)
	}
}

func TestContextCancelStopsWait(t *testing.T) {
	e := newEnv(t)
	tl := &tools{
		d:      Deps{Messages: e.d.Messages, Inboxes: e.d.Inboxes, Events: e.d.Events, MaxWait: time.Minute},
		access: &authz.Access{Admin: true},
	}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	_, _, err := tl.waitForMessage(ctx, nil, waitInput{InboxID: e.staging.ID, TimeoutSeconds: 30})
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("err = %v", err)
	}
}
