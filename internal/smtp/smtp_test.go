package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	netsmtp "net/smtp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

type env struct {
	addr     string
	messages *sqlite.MessageStore
	blobs    *sqlite.BlobStore
	inboxes  *inbox.Service

	mu       sync.Mutex
	notified []*store.Message
}

func start(t *testing.T, opts ...func(*env, *Deps)) *env {
	return startWith(t, Config{Domain: "test", MaxMessageBytes: 1 << 20}, opts...)
}

func startWith(t *testing.T, cfg Config, opts ...func(*env, *Deps)) *env {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	box, _ := secret.New(bytes.Repeat([]byte{9}, secret.KeySize))

	e := &env{
		messages: sqlite.NewMessageStore(db),
		blobs:    sqlite.NewBlobStore(db),
		inboxes:  &inbox.Service{Inboxes: sqlite.NewInboxStore(db), Box: box},
	}
	deps := Deps{
		Inboxes:  e.inboxes.Inboxes,
		Messages: e.messages,
		Blobs:    e.blobs,
		Creds:    e.inboxes,
		Log:      slog.New(slog.DiscardHandler),
		OnMessage: func(m *store.Message) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.notified = append(e.notified, m)
		},
	}
	for _, o := range opts {
		o(e, &deps)
	}
	srv := New(cfg, deps)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	e.addr = ln.Addr().String()
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return e
}

func (e *env) newInbox(t *testing.T, name string) (*store.Inbox, inbox.Credentials) {
	t.Helper()
	in, creds, err := e.inboxes.Create(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return in, creds
}

func (e *env) list(t *testing.T, inboxID string) []store.Message {
	t.Helper()
	p, err := e.messages.List(context.Background(), store.ListQuery{InboxID: inboxID})
	if err != nil {
		t.Fatal(err)
	}
	return p.Messages
}

const ticketMail = "From: \"Korus\" <noreply@app.test>\r\n" +
	"To: bob@example.com\r\n" +
	"Subject: Your tickets\r\n" +
	"Date: Sun, 29 Nov 2026 10:42:07 +0100\r\n" +
	"Message-ID: <t1@app.test>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
	"--b\r\nContent-Type: text/plain\r\n\r\nHello\r\n" +
	"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=t.pdf\r\n\r\n%PDF-1.4\r\n" +
	"--b--\r\n"

func send(addr string, auth netsmtp.Auth, from string, to []string, msg string) error {
	return netsmtp.SendMail(addr, auth, from, to, []byte(msg))
}

func TestDeliversToAuthenticatedInbox(t *testing.T) {
	e := start(t)
	staging, sc := e.newInbox(t, "Staging")
	other, _ := e.newInbox(t, "Other")

	auth := netsmtp.PlainAuth("", sc.Username, sc.Password, "127.0.0.1")
	err := send(e.addr, auth, "bounce@app.test", []string{"bob@example.com", "audit@acme.test"}, ticketMail)
	if err != nil {
		t.Fatal(err)
	}

	msgs := e.list(t, staging.ID)
	if len(msgs) != 1 {
		t.Fatalf("staging has %d messages", len(msgs))
	}
	if n := len(e.list(t, other.ID)); n != 0 {
		t.Fatalf("other inbox got %d messages", n)
	}

	m, err := e.messages.Get(context.Background(), msgs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "Your tickets" || m.From[0].Name != "Korus" || m.EnvelopeFrom != "bounce@app.test" ||
		len(m.EnvelopeRcpt) != 2 || !m.HasAttachments || m.SentAt == nil {
		t.Fatalf("parsed fields: %+v", m)
	}
	if len(m.Bcc) != 1 || m.Bcc[0].Address != "audit@acme.test" {
		t.Fatalf("envelope-only recipient should be Bcc: %+v", m.Bcc)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Filename != "t.pdf" {
		t.Fatalf("attachments: %+v", m.Attachments)
	}

	rc, err := e.blobs.Get(context.Background(), m.BlobKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !strings.Contains(string(raw), "Subject: Your tickets") {
		t.Fatal("raw source not stored")
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.notified) != 1 || e.notified[0].ID != m.ID {
		t.Fatalf("OnMessage not called: %v", e.notified)
	}
}

// loginAuth implements AUTH LOGIN for net/smtp.
type loginAuth struct{ user, pass string }

func (a loginAuth) Start(*netsmtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch string(fromServer) {
	case "Username:":
		return []byte(a.user), nil
	case "Password:":
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected challenge " + string(fromServer))
}

func TestAuthLogin(t *testing.T) {
	e := start(t)
	in, c := e.newInbox(t, "Login")
	if err := send(e.addr, loginAuth{c.Username, c.Password}, "a@app.test", []string{"b@example.com"}, "Subject: hi\r\n\r\nbody\r\n"); err != nil {
		t.Fatal(err)
	}
	if n := len(e.list(t, in.ID)); n != 1 {
		t.Fatalf("got %d messages", n)
	}
}

func TestAuthFailures(t *testing.T) {
	e := start(t)
	in, c := e.newInbox(t, "Secure")

	cases := map[string]netsmtp.Auth{
		"wrong password": netsmtp.PlainAuth("", c.Username, c.Password+"x", "127.0.0.1"),
		"unknown user":   netsmtp.PlainAuth("", "nobody", c.Password, "127.0.0.1"),
	}
	for name, auth := range cases {
		err := send(e.addr, auth, "a@app.test", []string{"b@example.com"}, "Subject: x\r\n\r\nx\r\n")
		if err == nil || !strings.Contains(err.Error(), "535") {
			t.Errorf("%s: want 535, got %v", name, err)
		}
	}

	err := send(e.addr, nil, "a@app.test", []string{"b@example.com"}, "Subject: x\r\n\r\nx\r\n")
	if err == nil || !strings.Contains(err.Error(), "530") {
		t.Errorf("no auth: want 530, got %v", err)
	}
	if n := len(e.list(t, in.ID)); n != 0 {
		t.Fatalf("rejected mail stored: %d", n)
	}
}

func TestMultipleMessagesPerSession(t *testing.T) {
	e := start(t)
	in, c := e.newInbox(t, "Batch")

	cl, err := netsmtp.Dial(e.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cl.Close() }()
	if err := cl.Auth(netsmtp.PlainAuth("", c.Username, c.Password, "127.0.0.1")); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := cl.Mail("a@app.test"); err != nil {
			t.Fatal(err)
		}
		if err := cl.Rcpt("b@example.com"); err != nil {
			t.Fatal(err)
		}
		w, err := cl.Data()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, "Subject: n"+string(rune('0'+i))+"\r\n\r\nx\r\n")
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	_ = cl.Quit()

	msgs := e.list(t, in.ID)
	if len(msgs) != 3 {
		t.Fatalf("got %d messages", len(msgs))
	}
	for _, m := range msgs {
		if len(m.EnvelopeRcpt) != 1 {
			t.Fatalf("envelope leaked across messages: %v", m.EnvelopeRcpt)
		}
	}
}

func TestDefaultInbox(t *testing.T) {
	var def *store.Inbox
	e := start(t, func(e *env, d *Deps) {
		in, _, err := e.inboxes.Create(context.Background(), "Local dev")
		if err != nil {
			t.Fatal(err)
		}
		def, d.DefaultInbox = in, in
	})
	staging, sc := e.newInbox(t, "Staging")

	// No AUTH → default inbox.
	if err := send(e.addr, nil, "a@app.test", []string{"b@example.com"}, "Subject: anon\r\n\r\nx\r\n"); err != nil {
		t.Fatal(err)
	}
	// Valid AUTH still routes to the authenticated inbox.
	if err := send(e.addr, netsmtp.PlainAuth("", sc.Username, sc.Password, "127.0.0.1"), "a@app.test", []string{"b@example.com"}, "Subject: authed\r\n\r\nx\r\n"); err != nil {
		t.Fatal(err)
	}
	// Bad AUTH is rejected, not silently routed to the default inbox.
	err := send(e.addr, netsmtp.PlainAuth("", sc.Username, "wrong", "127.0.0.1"), "a@app.test", []string{"b@example.com"}, "Subject: bad\r\n\r\nx\r\n")
	if err == nil || !strings.Contains(err.Error(), "535") {
		t.Fatalf("bad auth with default inbox: want 535, got %v", err)
	}

	if msgs := e.list(t, def.ID); len(msgs) != 1 || msgs[0].Subject != "anon" {
		t.Fatalf("default inbox: %+v", msgs)
	}
	if msgs := e.list(t, staging.ID); len(msgs) != 1 || msgs[0].Subject != "authed" {
		t.Fatalf("staging inbox: %+v", msgs)
	}
}

func tlsConfig(t *testing.T) *tls.Config {
	t.Helper()
	c, fp, err := SelfSignedTLS("127.0.0.1")
	if err != nil || len(fp) != 64 {
		t.Fatalf("self-signed: %v %q", err, fp)
	}
	return c
}

// sendTLS does STARTTLS (when useTLS), then AUTH PLAIN, then one message.
func sendTLS(t *testing.T, addr string, c inbox.Credentials, useTLS bool, subject string) error {
	t.Helper()
	cl, err := netsmtp.Dial(addr)
	if err != nil {
		return err
	}
	defer func() { _ = cl.Close() }()
	if ok, _ := cl.Extension("STARTTLS"); !ok {
		return errors.New("STARTTLS not advertised")
	}
	if useTLS {
		if err := cl.StartTLS(&tls.Config{InsecureSkipVerify: true}); err != nil { //nolint:gosec // self-signed test cert
			return err
		}
	}
	if err := cl.Auth(netsmtp.PlainAuth("", c.Username, c.Password, "127.0.0.1")); err != nil {
		return err
	}
	if err := cl.Mail("a@app.test"); err != nil {
		return err
	}
	if err := cl.Rcpt("b@example.com"); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	_, _ = io.WriteString(w, "Subject: "+subject+"\r\n\r\nx\r\n")
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

func TestStartTLS(t *testing.T) {
	e := startWith(t, Config{Domain: "test", MaxMessageBytes: 1 << 20, TLS: tlsConfig(t)})
	in, c := e.newInbox(t, "TLS")
	if err := sendTLS(t, e.addr, c, true, "over tls"); err != nil {
		t.Fatal(err)
	}
	// STARTTLS is optional: plaintext AUTH still works.
	if err := sendTLS(t, e.addr, c, false, "plain"); err != nil {
		t.Fatal(err)
	}
	if n := len(e.list(t, in.ID)); n != 2 {
		t.Fatalf("got %d messages", n)
	}
}

func TestRequireTLS(t *testing.T) {
	e := startWith(t, Config{Domain: "test", MaxMessageBytes: 1 << 20, TLS: tlsConfig(t), RequireTLS: true})
	in, c := e.newInbox(t, "Strict")

	if err := sendTLS(t, e.addr, c, false, "plain"); err == nil {
		t.Fatal("plaintext AUTH must be refused when TLS is required")
	}
	if err := sendTLS(t, e.addr, c, true, "over tls"); err != nil {
		t.Fatalf("AUTH after STARTTLS: %v", err)
	}
	if msgs := e.list(t, in.ID); len(msgs) != 1 || msgs[0].Subject != "over tls" {
		t.Fatalf("messages: %+v", msgs)
	}
}

func TestSizeLimits(t *testing.T) {
	e := startWith(t, Config{Domain: "test", MaxMessageBytes: 2000})
	big, bc := e.newInbox(t, "Global limit")
	small, sc := e.newInbox(t, "Small")
	small.Limits.MaxMessageBytes = ptr(int64(300))
	if err := e.inboxes.Inboxes.Update(context.Background(), small); err != nil {
		t.Fatal(err)
	}

	// Wrapped at 76 chars like real mail (go-smtp limits line length separately).
	body := func(n int) string {
		return "Subject: s\r\n\r\n" + strings.Repeat(strings.Repeat("x", 74)+"\r\n", n/76+1)
	}
	auth := func(c inbox.Credentials) netsmtp.Auth {
		return netsmtp.PlainAuth("", c.Username, c.Password, "127.0.0.1")
	}

	// SIZE is advertised with the global limit.
	cl, err := netsmtp.Dial(e.addr)
	if err != nil {
		t.Fatal(err)
	}
	if ok, param := cl.Extension("SIZE"); !ok || param != "2000" {
		t.Errorf("SIZE extension: %v %q", ok, param)
	}
	_ = cl.Close()

	cases := []struct {
		name  string
		creds inbox.Credentials
		size  int
		ok    bool
	}{
		{"under global", bc, 1000, true},
		{"over global", bc, 5000, false},
		{"under inbox limit", sc, 100, true},
		{"over inbox limit, under global", sc, 1000, false},
	}
	for _, tc := range cases {
		err := send(e.addr, auth(tc.creds), "a@app.test", []string{"b@example.com"}, body(tc.size))
		if tc.ok && err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if !tc.ok && (err == nil || !strings.Contains(err.Error(), "552")) {
			t.Errorf("%s: want 552, got %v", tc.name, err)
		}
	}
	if n := len(e.list(t, big.ID)); n != 1 {
		t.Errorf("global inbox stored %d, want 1", n)
	}
	if n := len(e.list(t, small.ID)); n != 1 {
		t.Errorf("small inbox stored %d, want 1", n)
	}
}

func ptr[T any](v T) *T { return &v }
