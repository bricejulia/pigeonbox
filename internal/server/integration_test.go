package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	netsmtp "net/smtp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/config"
	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/server"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// stack is a real pigeonbox (HTTP + SMTP on ephemeral ports, OIDC mode).
type stack struct {
	t      *testing.T
	run    server.Running
	base   string
	client *http.Client
}

func start(t *testing.T) *stack {
	t.Helper()
	return startWithLog(t, io.Discard)
}

func startWithLog(t *testing.T, logs io.Writer) *stack {
	t.Helper()
	env := map[string]string{
		"PIGEONBOX_AUTH": "oidc", "PIGEONBOX_BASE_URL": "http://127.0.0.1",
		// Discovery is lazy: never contacted unless someone logs in.
		"PIGEONBOX_OIDC_ISSUER": "http://127.0.0.1:1/unused", "PIGEONBOX_OIDC_CLIENT_ID": "x",
		"PIGEONBOX_HTTP_ADDR": "127.0.0.1:0", "PIGEONBOX_SMTP_ADDR": "127.0.0.1:0",
		"PIGEONBOX_DATA_DIR": t.TempDir(),
	}
	cfg, _, err := config.Load("serve", nil, func(k string) string { return env[k] }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan server.Running, 1)
	done := make(chan error, 1)
	go func() {
		done <- server.RunNotify(ctx, cfg, "test", slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})), func(r server.Running) { ready <- r })
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("server: %v", err)
		}
	})
	select {
	case r := <-ready:
		// Own client, idle connections closed before the server stops:
		// http.Server.Shutdown waits up to 5s for connections that were
		// dialed but never used (Go's transport may dial spares).
		client := &http.Client{Transport: &http.Transport{}}
		t.Cleanup(client.CloseIdleConnections)
		return &stack{t: t, run: r, base: "http://" + r.HTTPAddr, client: client}
	case err := <-done:
		t.Fatalf("server did not start: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server start timeout")
	}
	return nil
}

func (s *stack) inbox(name string) (*store.Inbox, inbox.Credentials) {
	s.t.Helper()
	in, creds, err := s.run.App.Inbox.Create(context.Background(), name)
	if err != nil {
		s.t.Fatal(err)
	}
	return in, creds
}

// send delivers a message with an attachment over SMTP AUTH.
func (s *stack) send(creds inbox.Credentials, subject string) {
	s.t.Helper()
	msg := "From: app@app.test\r\nTo: bob@example.com\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/html\r\n\r\n<p>" + subject + "</p>\r\n" +
		"--B\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=\"a.txt\"\r\n\r\nhello\r\n--B--\r\n"
	a := netsmtp.PlainAuth("", creds.Username, creds.Password, "127.0.0.1")
	if err := netsmtp.SendMail(s.run.SMTPAddr, a, "app@app.test", []string{"bob@example.com"}, []byte(msg)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stack) user(email string, role store.Role, grants map[string]store.InboxRole) *http.Cookie {
	s.t.Helper()
	ctx := context.Background()
	u, err := s.run.App.Users.Create(ctx, email, "", role)
	if err != nil {
		s.t.Fatal(err)
	}
	for inboxID, r := range grants {
		if err := s.run.App.Grants.Set(ctx, &store.Grant{InboxID: inboxID, UserID: u.ID, Role: r}); err != nil {
			s.t.Fatal(err)
		}
	}
	tok, _, err := s.run.App.Sessions.Create(ctx, u.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return &http.Cookie{Name: auth.CookieName, Value: tok}
}

func (s *stack) do(method, path, body string, c *http.Cookie) (int, string) {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.base+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c != nil {
		req.AddCookie(c)
	}
	res, err := s.client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// latest returns the newest message (and its first attachment) of an inbox
// as seen by the store, bypassing access control.
func (s *stack) latest(inboxID string) (msgID, attID string) {
	s.t.Helper()
	ctx := context.Background()
	for range 50 {
		page, err := s.run.App.Messages.List(ctx, store.ListQuery{InboxID: inboxID, Limit: 1})
		if err == nil && len(page.Messages) > 0 {
			m, err := s.run.App.Messages.Get(ctx, page.Messages[0].ID)
			if err != nil {
				s.t.Fatal(err)
			}
			return m.ID, m.Attachments[0].ID
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatal("no message delivered")
	return "", ""
}

// TestAccessMatrix: real SMTP in, REST out, for each role × operation.
func TestAccessMatrix(t *testing.T) {
	s := start(t)
	staging, stagingCreds := s.inbox("Staging")
	other, otherCreds := s.inbox("Other")
	s.send(stagingCreds, "staging mail")
	s.send(otherCreds, "other mail")
	msg, att := s.latest(staging.ID)
	otherMsg, _ := s.latest(other.ID)

	roles := []string{"admin", "manager", "viewer", "outsider"}
	cookies := map[string]*http.Cookie{
		"admin":    s.user("admin@x.test", store.RoleAdmin, nil),
		"manager":  s.user("manager@x.test", store.RoleMember, map[string]store.InboxRole{staging.ID: store.InboxManager}),
		"viewer":   s.user("viewer@x.test", store.RoleMember, map[string]store.InboxRole{staging.ID: store.InboxViewer}),
		"outsider": s.user("outsider@x.test", store.RoleMember, nil),
	}
	s.user("extra@x.test", store.RoleMember, nil)

	type op struct {
		name   string
		method string
		path   func() string
		body   string
		want   [4]int // admin, manager, viewer, outsider
	}
	fresh := func() string { // a new message to delete
		s.send(stagingCreds, "to delete")
		id, _ := s.latest(staging.ID)
		return "/api/v1/messages/" + id
	}
	fixed := func(p string) func() string { return func() string { return p } }
	ops := []op{
		{"list inboxes", "GET", fixed("/api/v1/inboxes"), "", [4]int{200, 200, 200, 200}},
		{"get inbox", "GET", fixed("/api/v1/inboxes/" + staging.ID), "", [4]int{200, 200, 200, 404}},
		{"rename inbox", "PATCH", fixed("/api/v1/inboxes/" + staging.ID), `{"name":"Staging"}`, [4]int{200, 200, 403, 404}},
		{"smtp settings", "GET", fixed("/api/v1/inboxes/" + staging.ID + "/smtp"), "", [4]int{200, 200, 403, 404}},
		{"inbox limits", "GET", fixed("/api/v1/inboxes/" + staging.ID + "/limits"), "", [4]int{200, 200, 403, 404}},
		{"default limits", "GET", fixed("/api/v1/settings/limits"), "", [4]int{200, 403, 403, 403}},
		{"create inbox", "POST", fixed("/api/v1/inboxes"), `{"name":"New"}`, [4]int{201, 403, 403, 403}},
		{"list messages", "GET", fixed("/api/v1/inboxes/" + staging.ID + "/messages"), "", [4]int{200, 200, 200, 404}},
		{"get message", "GET", fixed("/api/v1/messages/" + msg), "", [4]int{200, 200, 200, 404}},
		{"text", "GET", fixed("/api/v1/messages/" + msg + "/text"), "", [4]int{200, 200, 200, 404}},
		{"html", "GET", fixed("/api/v1/messages/" + msg + "/html"), "", [4]int{200, 200, 200, 404}},
		{"raw", "GET", fixed("/api/v1/messages/" + msg + "/raw"), "", [4]int{200, 200, 200, 404}},
		{"attachment", "GET", fixed("/api/v1/messages/" + msg + "/attachments/" + att), "", [4]int{200, 200, 200, 404}},
		{"mark unread", "PUT", fixed("/api/v1/messages/" + msg + "/read"), `{"isRead":false}`, [4]int{204, 204, 204, 404}},
		{"members", "GET", fixed("/api/v1/inboxes/" + staging.ID + "/members"), "", [4]int{200, 200, 403, 404}},
		{"add member", "POST", fixed("/api/v1/inboxes/" + staging.ID + "/members"), `{"email":"extra@x.test","role":"viewer"}`, [4]int{200, 200, 403, 404}},
		{"delete message", "DELETE", fresh, "", [4]int{204, 204, 403, 404}},
		{"other inbox", "GET", fixed("/api/v1/inboxes/" + other.ID + "/messages"), "", [4]int{200, 404, 404, 404}},
		{"other message", "GET", fixed("/api/v1/messages/" + otherMsg), "", [4]int{200, 404, 404, 404}},
		{"users", "GET", fixed("/api/v1/users"), "", [4]int{200, 403, 403, 403}},
		{"delete other inbox", "DELETE", fixed("/api/v1/inboxes/" + other.ID), "", [4]int{204, 403, 403, 403}},
		{"clear inbox", "DELETE", fixed("/api/v1/inboxes/" + staging.ID + "/messages"), "", [4]int{204, 204, 403, 404}},
	}

	if code, _ := s.do("GET", "/api/v1/inboxes", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
	// Reverse role order for destructive ops: refused roles first, so the
	// resource still exists when the allowed ones run.
	for _, o := range ops {
		for i := len(roles) - 1; i >= 0; i-- {
			code, body := s.do(o.method, o.path(), o.body, cookies[roles[i]])
			if code != o.want[i] {
				t.Errorf("%-14s %-8s %s: got %d want %d %s", o.name, roles[i], o.method, code, o.want[i], strings.TrimSpace(body))
			}
		}
	}

	visible := map[string]int{"admin": 2, "manager": 1, "viewer": 1, "outsider": 0}
	for role, n := range visible {
		_, body := s.do("GET", "/api/v1/inboxes", "", cookies[role])
		if got := strings.Count(body, `"unreadCount"`); got != n {
			t.Errorf("%s sees %d inboxes, want %d", role, got, n)
		}
	}
}

// TestLiveEventsRespectAccess: mail to an inbox the viewer cannot see never
// reaches their stream.
func TestLiveEventsRespectAccess(t *testing.T) {
	s := start(t)
	staging, stagingCreds := s.inbox("Staging")
	_, otherCreds := s.inbox("Other")
	viewer := s.user("viewer@x.test", store.RoleMember, map[string]store.InboxRole{staging.ID: store.InboxViewer})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api/v1/events", nil)
	req.AddCookie(viewer)
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") && strings.Contains(l, "subject") {
				data <- l
			}
		}
	}()
	s.send(otherCreds, "secret other")
	s.send(stagingCreds, "visible staging")
	select {
	case l := <-data:
		if !strings.Contains(l, "visible staging") {
			t.Fatalf("first event leaked another inbox: %s", l)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
	}
}

// TestRotateSMTPPassword: the old password stops working at once over real
// SMTP, and no password ever reaches the logs.
func TestRotateSMTPPassword(t *testing.T) {
	var logs syncBuffer
	s := startWithLog(t, &logs)
	in, old := s.inbox("Staging")
	admin := s.user("admin@x.test", store.RoleAdmin, nil)
	s.send(old, "before rotation")

	code, body := s.do("POST", "/api/v1/inboxes/"+in.ID+"/smtp/rotate", "", admin)
	if code != http.StatusOK {
		t.Fatalf("rotate: %d %s", code, body)
	}
	var rotated struct{ Username, Password string }
	if err := json.Unmarshal([]byte(body), &rotated); err != nil {
		t.Fatal(err)
	}
	a := netsmtp.PlainAuth("", old.Username, old.Password, "127.0.0.1")
	err := netsmtp.SendMail(s.run.SMTPAddr, a, "app@app.test", []string{"bob@example.com"}, []byte("Subject: x\r\n\r\nx\r\n"))
	if err == nil || !strings.Contains(err.Error(), "535") {
		t.Fatalf("old password still accepted: %v", err)
	}
	s.send(inbox.Credentials{Username: rotated.Username, Password: rotated.Password}, "after rotation")

	for _, pw := range []string{old.Password, rotated.Password} {
		if strings.Contains(logs.String(), pw) {
			t.Fatalf("password %q found in logs", pw)
		}
	}
	if !strings.Contains(logs.String(), "smtp password rotated") {
		t.Fatal("rotation not logged")
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestDefaultSizeLimitAppliesToSMTP: an admin lowering the default size makes
// SMTP reject larger mail with 552, without restart.
func TestDefaultSizeLimitAppliesToSMTP(t *testing.T) {
	s := start(t)
	_, creds := s.inbox("Staging")
	admin := s.user("admin@x.test", store.RoleAdmin, nil)
	if code, body := s.do("PUT", "/api/v1/settings/limits", `{"maxMessages":1000,"ttlSeconds":604800,"maxMessageBytes":2048}`, admin); code != 200 {
		t.Fatalf("set defaults: %d %s", code, body)
	}
	big := "Subject: big\r\n\r\n" + strings.Repeat("x", 70) + "\r\n"
	big = strings.Repeat(big[len("Subject: big\r\n\r\n"):], 50)
	a := netsmtp.PlainAuth("", creds.Username, creds.Password, "127.0.0.1")
	err := netsmtp.SendMail(s.run.SMTPAddr, a, "app@app.test", []string{"bob@example.com"}, []byte("Subject: big\r\n\r\n"+big))
	if err == nil || !strings.Contains(err.Error(), "552") {
		t.Fatalf("3.6 KB message with a 2 KB default: %v", err)
	}
	s.send(creds, "small enough")
}

// TestTokenMatrix: tokens over a real server, incl. SSE with a bearer token.
func TestTokenMatrix(t *testing.T) {
	s := start(t)
	staging, stagingCreds := s.inbox("Staging")
	other, otherCreds := s.inbox("Other")
	s.send(stagingCreds, "staging mail")
	s.send(otherCreds, "other mail")
	msg, _ := s.latest(staging.ID)
	admin := s.user("admin@x.test", store.RoleAdmin, nil)

	token := func(body string) string {
		code, out := s.do("POST", "/api/v1/tokens", body, admin)
		if code != http.StatusCreated {
			t.Fatalf("create token: %d %s", code, out)
		}
		var tk struct{ Token string }
		_ = json.Unmarshal([]byte(out), &tk)
		return tk.Token
	}
	tokens := map[string]string{
		"full":      token(`{"name":"full"}`),
		"read-only": token(`{"name":"ro","readOnly":true}`),
		"scoped":    token(`{"name":"scoped","inboxIds":["` + staging.ID + `"]}`),
	}
	call := func(method, path, tok string) int {
		req, _ := http.NewRequest(method, s.base+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := s.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for _, c := range []struct {
		name, method, path string
		want               map[string]int
	}{
		{"read staging", "GET", "/api/v1/messages/" + msg, map[string]int{"full": 200, "read-only": 200, "scoped": 200}},
		{"read other inbox", "GET", "/api/v1/inboxes/" + other.ID + "/messages", map[string]int{"full": 200, "read-only": 200, "scoped": 404}},
		{"users", "GET", "/api/v1/users", map[string]int{"full": 200, "read-only": 403, "scoped": 403}},
		{"list tokens", "GET", "/api/v1/tokens", map[string]int{"full": 403, "read-only": 403, "scoped": 403}},
		{"clear staging", "DELETE", "/api/v1/inboxes/" + staging.ID + "/messages", map[string]int{"read-only": 403, "scoped": 204, "full": 204}},
	} {
		for _, name := range []string{"read-only", "scoped", "full"} {
			if got := call(c.method, c.path, tokens[name]); got != c.want[name] {
				t.Errorf("%-16s %-9s: got %d want %d", c.name, name, got, c.want[name])
			}
		}
	}

	// SSE with a scoped bearer token: only its inbox's events.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+tokens["scoped"])
	res, err := s.client.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("sse with token: %v %v", err, res)
	}
	defer func() { _ = res.Body.Close() }()
	data := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if l := sc.Text(); strings.Contains(l, "subject") {
				data <- l
			}
		}
	}()
	s.send(otherCreds, "hidden from scoped token")
	s.send(stagingCreds, "visible to scoped token")
	select {
	case l := <-data:
		if !strings.Contains(l, "visible to scoped token") {
			t.Fatalf("scoped token stream leaked: %s", l)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event on token stream")
	}
}

// TestMaxCountEviction: an inbox limited to 2 messages keeps the newest 2
// as mail arrives over SMTP.
func TestMaxCountEviction(t *testing.T) {
	s := start(t)
	in, creds := s.inbox("Staging")
	admin := s.user("admin@x.test", store.RoleAdmin, nil)
	if code, body := s.do("PUT", "/api/v1/inboxes/"+in.ID+"/limits", `{"maxMessages":2}`, admin); code != 200 {
		t.Fatalf("limits: %d %s", code, body)
	}
	for i := range 4 {
		s.send(creds, fmt.Sprintf("mail %d", i))
	}
	_, body := s.do("GET", "/api/v1/inboxes/"+in.ID+"/messages", "", admin)
	if strings.Count(body, `"subject"`) != 2 || !strings.Contains(body, "mail 3") || !strings.Contains(body, "mail 2") {
		t.Fatalf("kept: %s", body)
	}

	// Retention metrics (#49), scraped anonymously like Prometheus does.
	code, m := s.do("GET", "/metrics", "", nil)
	if code != 200 || !strings.Contains(m, `pigeonbox_messages_pruned_total{reason="evicted"} 2`) ||
		!strings.Contains(m, `pigeonbox_messages_pruned_total{reason="expired"} 0`) ||
		!strings.Contains(m, "pigeonbox_database_size_bytes ") || strings.Contains(m, "pigeonbox_database_size_bytes 0\n") {
		t.Fatalf("metrics: %d\n%s", code, m)
	}
}

// TestMetrics: SMTP, HTTP and SSE metrics against a real server.
func TestMetrics(t *testing.T) {
	s := start(t)
	in, creds := s.inbox("Staging")
	admin := s.user("admin@x.test", store.RoleAdmin, nil)
	s.send(creds, "counted")
	a := netsmtp.PlainAuth("", creds.Username, "wrong-password", "127.0.0.1")
	if err := netsmtp.SendMail(s.run.SMTPAddr, a, "x@app.test", []string{"b@example.com"}, []byte("Subject: x\r\n\r\nx\r\n")); err == nil {
		t.Fatal("wrong password accepted")
	}
	if code, _ := s.do("GET", "/api/v1/inboxes/"+in.ID+"/messages", "", admin); code != 200 {
		t.Fatal("list")
	}
	s.do("GET", "/api/v1/messages/does-not-exist", "", admin)

	// An open SSE stream shows in the clients gauge.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api/v1/events", nil)
	req.AddCookie(admin)
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	_, m := s.do("GET", "/metrics", "", nil)
	for _, want := range []string{
		"pigeonbox_smtp_messages_received_total 1",
		"pigeonbox_smtp_auth_failures_total 1",
		"pigeonbox_smtp_sessions_total 2",
		`pigeonbox_smtp_messages_rejected_total{reason="too_large"} 0`,
		`pigeonbox_http_requests_total{code="200",method="GET",route="GET /api/v1/inboxes/{inboxId}/messages"} 1`,
		`pigeonbox_http_requests_total{code="404",method="GET",route="GET /api/v1/messages/{id}"} 1`,
		`pigeonbox_http_request_duration_seconds_count{method="GET",route="GET /api/v1/inboxes/{inboxId}/messages"} 1`,
		"pigeonbox_sse_clients 1",
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(m, `route="GET /api/v1/events"`) && strings.Contains(m, `pigeonbox_http_request_duration_seconds_count{method="GET",route="GET /api/v1/events"}`) {
		t.Error("SSE must not be timed")
	}
	if t.Failed() {
		t.Log(m)
	}
}
