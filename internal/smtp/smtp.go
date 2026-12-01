// Package smtp implements the catching SMTP server: it authenticates clients
// with per-inbox credentials and stores every message in that inbox.
package smtp

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"time"
	"uuid"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"

	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/mail"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Config configures the SMTP listener.
type Config struct {
	Addr            string
	Domain          string
	MaxMessageBytes int64
	// TLS enables STARTTLS when non-nil.
	TLS *tls.Config
	// RequireTLS rejects AUTH until STARTTLS is done.
	RequireTLS bool
}

// Deps are the stores and services the SMTP server writes to.
type Deps struct {
	Inboxes  store.InboxStore
	Messages store.MessageStore
	Blobs    store.BlobStore
	Creds    *inbox.Service
	Log      *slog.Logger
	// OnMessage, if set, is called after a message is stored.
	OnMessage func(*store.Message)
	// DefaultInbox, if set, receives mail from clients that do not
	// authenticate. Failed AUTH attempts are still rejected.
	DefaultInbox *store.Inbox
	// MaxBytes, if set, returns the inbox's effective size limit (per-inbox
	// override or instance default). Without it only the override applies.
	MaxBytes func(ctx context.Context, in *store.Inbox) (int64, error)
	// Observer, if set, is told about sessions and outcomes (metrics).
	Observer Observer
}

// Rejection reasons reported to Observer.Rejected.
const (
	RejectTooLarge     = "too_large"
	RejectAuthRequired = "auth_required"
	RejectStorage      = "storage"
)

// Observer receives SMTP events. Implementations must be fast and safe for
// concurrent use.
type Observer interface {
	SessionOpened()
	SessionClosed()
	AuthFailed()
	Received(size int)
	Rejected(reason string)
}

type noopObserver struct{}

func (noopObserver) SessionOpened()  {}
func (noopObserver) SessionClosed()  {}
func (noopObserver) AuthFailed()     {}
func (noopObserver) Received(int)    {}
func (noopObserver) Rejected(string) {}

func (d Deps) obs() Observer {
	if d.Observer == nil {
		return noopObserver{}
	}
	return d.Observer
}

// Server wraps a go-smtp server.
type Server struct {
	srv *gosmtp.Server
	log *slog.Logger
}

// New builds the SMTP server.
func New(cfg Config, d Deps) *Server {
	s := gosmtp.NewServer(&backend{d: d})
	s.Addr = cfg.Addr
	s.Domain = cfg.Domain
	s.MaxMessageBytes = cfg.MaxMessageBytes
	s.MaxRecipients = 100
	s.ReadTimeout = 60 * time.Second
	s.WriteTimeout = 60 * time.Second
	// Plaintext AUTH is the norm for apps under test; STARTTLS is optional
	// unless RequireTLS is set.
	s.TLSConfig = cfg.TLS
	s.AllowInsecureAuth = !cfg.RequireTLS
	s.ErrorLog = slogAdapter{d.Log}
	return &Server{srv: s, log: d.Log}
}

// Serve accepts connections on l until Shutdown.
func (s *Server) Serve(l net.Listener) error {
	s.log.Info("smtp listening", "addr", l.Addr().String())
	err := s.srv.Serve(l)
	if errors.Is(err, gosmtp.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown stops accepting connections and waits for open sessions.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

type backend struct {
	d Deps
}

func (b *backend) NewSession(c *gosmtp.Conn) (gosmtp.Session, error) {
	b.d.obs().SessionOpened()
	return &session{d: b.d, remote: c.Conn().RemoteAddr().String(), maxBytes: c.Server().MaxMessageBytes}, nil
}

type session struct {
	d        Deps
	remote   string
	maxBytes int64 // global limit; go-smtp enforces it while reading
	inbox    *store.Inbox
	from     string
	rcpts    []string
}

var _ gosmtp.AuthSession = (*session)(nil)

func (s *session) AuthMechanisms() []string { return []string{sasl.Plain, sasl.Login} }

func (s *session) Auth(mech string) (sasl.Server, error) {
	switch mech {
	case sasl.Plain:
		return sasl.NewPlainServer(func(_, username, password string) error {
			return s.login(username, password)
		}), nil
	case sasl.Login:
		return &loginServer{check: s.login}, nil
	}
	return nil, gosmtp.ErrAuthUnknownMechanism
}

// dummyPassword is compared against when the username is unknown, so a
// failed lookup takes about as long as a wrong password.
var dummyPassword = []byte("pigeonbox-dummy-password-000000")

func (s *session) login(username, password string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	in, err := s.d.Inboxes.GetBySMTPUsername(ctx, username)
	want := dummyPassword
	if err == nil {
		pw, derr := s.d.Creds.Password(in)
		if derr != nil {
			s.d.Log.Error("smtp auth: cannot decrypt inbox password", "inbox", in.ID, "err", derr)
			return gosmtp.ErrAuthFailed
		}
		want = []byte(pw)
	} else if !errors.Is(err, store.ErrNotFound) {
		s.d.Log.Error("smtp auth: lookup failed", "err", err)
		return &gosmtp.SMTPError{Code: 454, EnhancedCode: gosmtp.EnhancedCode{4, 7, 0}, Message: "Temporary authentication failure"}
	}

	if subtle.ConstantTimeCompare(want, []byte(password)) != 1 || err != nil {
		s.d.Log.Info("smtp auth failed", "remote", s.remote, "username", username)
		s.d.obs().AuthFailed()
		return gosmtp.ErrAuthFailed
	}
	s.inbox = in
	return nil
}

// errAuthRequired follows RFC 4954 (go-smtp's own uses 502).
var errAuthRequired = &gosmtp.SMTPError{Code: 530, EnhancedCode: gosmtp.EnhancedCode{5, 7, 0}, Message: "Authentication required"}

func (s *session) Mail(from string, _ *gosmtp.MailOptions) error {
	if s.inbox == nil {
		if s.d.DefaultInbox == nil {
			s.d.obs().Rejected(RejectAuthRequired)
			return errAuthRequired
		}
		s.inbox = s.d.DefaultInbox
	}
	s.from = from
	return nil
}

func (s *session) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	s.rcpts = append(s.rcpts, to)
	return nil
}

var errTooLarge = &gosmtp.SMTPError{Code: 552, EnhancedCode: gosmtp.EnhancedCode{5, 3, 4}, Message: "Message exceeds inbox size limit"}

func (s *session) Data(r io.Reader) error {
	limit := s.maxBytes
	inboxLimit := s.inbox.Limits.MaxMessageBytes
	if s.d.MaxBytes != nil {
		lctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		l, err := s.d.MaxBytes(lctx, s.inbox)
		cancel()
		if err != nil {
			_, _ = io.Copy(io.Discard, r) // go-smtp requires r to be consumed
			return s.storeError("limits", err)
		}
		inboxLimit = &l
	}
	if l := inboxLimit; l != nil && *l > 0 && (limit <= 0 || *l < limit) {
		limit = *l
	}
	var raw []byte
	var err error
	if limit > 0 {
		raw, err = io.ReadAll(io.LimitReader(r, limit+1))
	} else {
		raw, err = io.ReadAll(r)
	}
	if err != nil {
		s.d.Log.Info("smtp message rejected", "inbox", s.inbox.ID, "remote", s.remote, "err", err)
		if errors.Is(err, gosmtp.ErrDataTooLarge) {
			s.d.obs().Rejected(RejectTooLarge)
		}
		return err // go-smtp turns ErrDataTooLarge (global limit) into 552
	}
	if limit > 0 && int64(len(raw)) > limit {
		_, _ = io.Copy(io.Discard, r) // go-smtp requires r to be consumed
		s.d.Log.Info("smtp message rejected: too large", "inbox", s.inbox.ID, "remote", s.remote, "limit", limit)
		s.d.obs().Rejected(RejectTooLarge)
		return errTooLarge
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	m := buildMessage(s.inbox.ID, s.from, s.rcpts, raw)
	if err := s.d.Blobs.Put(ctx, m.BlobKey, bytes.NewReader(raw)); err != nil {
		return s.storeError("blob", err)
	}
	if err := s.d.Messages.Insert(ctx, m); err != nil {
		return s.storeError("message", err)
	}
	s.d.Log.Info("message received", "inbox", s.inbox.ID, "message", m.ID, "size", m.Size, "remote", s.remote)
	s.d.obs().Received(len(raw))
	if s.d.OnMessage != nil {
		s.d.OnMessage(m)
	}
	return nil
}

func (s *session) storeError(what string, err error) error {
	s.d.obs().Rejected(RejectStorage)
	s.d.Log.Error("smtp: store "+what, "inbox", s.inbox.ID, "err", err)
	return &gosmtp.SMTPError{Code: 451, EnhancedCode: gosmtp.EnhancedCode{4, 3, 0}, Message: "Temporary storage failure, try again"}
}

func (s *session) Reset() {
	s.from, s.rcpts = "", nil
}

// Logout is called once when the connection closes.
func (s *session) Logout() error {
	s.d.obs().SessionClosed()
	return nil
}

// buildMessage maps a raw message plus SMTP envelope to a store.Message.
func buildMessage(inboxID, from string, rcpts []string, raw []byte) *store.Message {
	p := mail.Parse(raw)
	id := uuid.NewV7().String()
	m := &store.Message{
		ID:           id,
		InboxID:      inboxID,
		BlobKey:      id,
		MessageID:    p.MessageID,
		Subject:      p.Subject,
		From:         p.From,
		To:           p.To,
		Cc:           p.Cc,
		Bcc:          p.Bcc,
		EnvelopeFrom: from,
		EnvelopeRcpt: rcpts,
		Size:         int64(len(raw)),
		SentAt:       p.Date,
	}
	// Recipients only on the envelope were Bcc'd.
	if len(m.Bcc) == 0 {
		m.Bcc = envelopeOnly(rcpts, p.To, p.Cc)
	}
	for _, part := range p.Parts {
		m.Attachments = append(m.Attachments, store.Attachment{
			PartIndex:   part.Index,
			Filename:    part.Filename,
			ContentType: part.ContentType,
			ContentID:   part.ContentID,
			Inline:      part.Inline,
			Size:        part.Size,
		})
	}
	return m
}

func envelopeOnly(rcpts []string, lists ...[]store.Address) []store.Address {
	seen := map[string]bool{}
	for _, l := range lists {
		for _, a := range l {
			seen[strings.ToLower(a.Address)] = true
		}
	}
	var out []store.Address
	for _, r := range rcpts {
		if !seen[strings.ToLower(r)] {
			out = append(out, store.Address{Address: r})
		}
	}
	return out
}

// loginServer implements the obsolete but widely used AUTH LOGIN mechanism.
type loginServer struct {
	check    func(username, password string) error
	username string
	step     int
}

func (l *loginServer) Next(response []byte) ([]byte, bool, error) {
	switch l.step {
	case 0:
		l.step++
		if response != nil { // initial response carries the username
			l.username = string(response)
			l.step++
			return []byte("Password:"), false, nil
		}
		return []byte("Username:"), false, nil
	case 1:
		l.username = string(response)
		l.step++
		return []byte("Password:"), false, nil
	default:
		return nil, true, l.check(l.username, string(response))
	}
}

type slogAdapter struct{ log *slog.Logger }

func (a slogAdapter) Printf(format string, v ...any) {
	a.log.Warn("smtp: " + fmt.Sprintf(format, v...))
}

func (a slogAdapter) Println(v ...any) { a.log.Warn("smtp: " + strings.TrimSpace(fmt.Sprintln(v...))) }
