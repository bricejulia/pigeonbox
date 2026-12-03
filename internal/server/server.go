// Package server wires storage, the HTTP and SMTP listeners, and their
// lifecycle.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/bricejulia/pigeonbox/internal/api"
	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/config"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/mcp"
	"github.com/bricejulia/pigeonbox/internal/metrics"
	"github.com/bricejulia/pigeonbox/internal/retention"
	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/smtp"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
	"github.com/bricejulia/pigeonbox/internal/ui"
	"github.com/bricejulia/pigeonbox/internal/users"
	"github.com/bricejulia/pigeonbox/web"
)

const shutdownTimeout = 15 * time.Second

// App holds opened storage and services. It is shared by the server and CLI
// commands that work on the data directory.
type App struct {
	DB       *sqlite.DB
	Inboxes  *sqlite.InboxStore
	Messages *sqlite.MessageStore
	Blobs    *sqlite.BlobStore
	Inbox    *inbox.Service
	Users    *users.Service
	Sessions *auth.Sessions
	Box      *secret.Box
	Grants   *sqlite.GrantStore
	Limits   *limits.Service
}

// Open opens the database and secret key in cfg.DataDir.
func Open(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	db, err := sqlite.Open(ctx, cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	box, src, err := secret.Load(cfg.DataDir, cfg.SecretKey)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("load secret key: %w", err)
	}
	switch src {
	case secret.SourceGenerated:
		log.Warn("generated a new secret key; back it up with the database", "file", cfg.DataDir+"/"+secret.KeyFileName)
	default:
		log.Debug("secret key loaded", "source", src)
	}

	inboxes := sqlite.NewInboxStore(db)
	userStore := sqlite.NewUserStore(db)
	sessionStore := sqlite.NewSessionStore(db)
	return &App{
		DB:       db,
		Inboxes:  inboxes,
		Messages: sqlite.NewMessageStore(db),
		Blobs:    sqlite.NewBlobStore(db),
		Inbox:    &inbox.Service{Inboxes: inboxes, Box: box},
		Users:    &users.Service{Users: userStore, Sessions: sessionStore},
		Sessions: &auth.Sessions{Store: sessionStore, Users: userStore},
		Box:      box,
		Grants:   sqlite.NewGrantStore(db),
		Limits:   &limits.Service{Settings: sqlite.NewSettingsStore(db), Cap: cfg.SMTPMaxMessageBytes},
	}, nil
}

// Close releases storage.
func (a *App) Close() error { return a.DB.Close() }

// Handler builds the root HTTP handler: API routes, the MCP endpoint (when
// withMCP), /metrics (when m is set) and the embedded UI. Cross-origin unsafe
// requests (CSRF) are rejected before reaching them.
func Handler(d api.Deps, m *metrics.Metrics, withMCP bool) http.Handler {
	mux := http.NewServeMux()
	api.New(mux, d)
	if withMCP {
		mux.Handle(mcp.Path, mcp.Handler(mcp.Deps{
			Version: d.Version, Inboxes: d.Inboxes, Messages: d.Messages, Blobs: d.Blobs,
			Grants: d.Grants, Auth: d.Auth, Events: d.Events, Log: d.Log,
		}))
	}
	mux.Handle("/", ui.Handler(web.Assets()))
	var h http.Handler = mux
	if m != nil {
		mux.Handle("GET /metrics", m.Handler())
		h = m.Middleware(mux)
	}
	return http.NewCrossOriginProtection().Handler(h)
}

// Running describes a started server, for callers that need its addresses
// (e.g. ":0" in tests) or storage.
type Running struct {
	App      *App
	HTTPAddr string
	SMTPAddr string
}

// Run serves HTTP and SMTP until ctx is cancelled, then shuts both down.
func Run(ctx context.Context, cfg config.Config, version string, log *slog.Logger) error {
	return RunNotify(ctx, cfg, version, log, nil)
}

// RunNotify is Run, calling ready (if set) once both listeners accept
// connections.
func RunNotify(ctx context.Context, cfg config.Config, version string, log *slog.Logger, ready func(Running)) error {
	app, err := Open(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer func() {
		if err := app.Close(); err != nil {
			log.Error("close database", "err", err)
		}
	}()
	log.Info("database ready", "dir", cfg.DataDir)
	if err := seedAdmins(ctx, app.Users, cfg.AdminEmails, log); err != nil {
		return err
	}

	httpLn, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen http: %w", err)
	}
	smtpLn, err := net.Listen("tcp", cfg.SMTPAddr)
	if err != nil {
		_ = httpLn.Close()
		return fmt.Errorf("listen smtp: %w", err)
	}

	bus := events.New()
	mets := metrics.New(app.DB.Size, log)
	keeper := &retention.Service{
		Inboxes: app.Inboxes, Messages: app.Messages, Blobs: app.Blobs, Limits: app.Limits, Events: bus, Log: log,
		OnPruned: mets.Pruned,
	}
	secure := strings.HasPrefix(cfg.BaseURL, "https://")
	tokens := &auth.Tokens{Store: sqlite.NewTokenStore(app.DB), Users: app.Users.Users}
	authn := &auth.Authenticator{Mode: auth.Mode(cfg.Auth), Sessions: app.Sessions, Tokens: tokens, SecureCookies: secure}
	var oidcFlow *auth.OIDC
	if authn.Mode == auth.ModeNone {
		log.Warn("AUTHENTICATION DISABLED (auth=none): every visitor is admin. Use only for local development.")
	} else {
		oidcFlow = &auth.OIDC{
			Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			RedirectURL: cfg.BaseURL + api.Prefix + "/v1/auth/callback", Scopes: cfg.OIDCScopes,
			Box: app.Box, CookiePath: api.Prefix + "/v1/auth", Secure: secure,
		}
		log.Info("OIDC login enabled", "issuer", cfg.OIDCIssuer, "redirect_uri", oidcFlow.RedirectURL)
	}
	go purgeSessions(ctx, app.Sessions, log)
	go keeper.Run(ctx, cfg.RetentionInterval)

	var defaultInbox *store.Inbox
	if name := cfg.SMTPDefaultInbox; name != "" {
		in, created, err := app.Inbox.Ensure(ctx, name)
		if err != nil {
			_, _ = httpLn.Close(), smtpLn.Close()
			return fmt.Errorf("default inbox: %w", err)
		}
		defaultInbox = in
		log.Info("smtp accepts unauthenticated mail into default inbox", "inbox", in.Name, "id", in.ID, "created", created)
	}
	smtpHost, smtpPort := cfg.SMTPPublic()
	smtpInfo := api.SMTPInfo{
		Host: smtpHost, Port: smtpPort,
		StartTLS:   cfg.SMTPTLSCert != "" || cfg.SMTPTLSSelfSigned,
		RequireTLS: cfg.SMTPRequireTLS,
	}
	if defaultInbox != nil {
		smtpInfo.DefaultInboxID = defaultInbox.ID
	}

	httpSrv := &http.Server{
		Handler: Handler(api.Deps{
			Version:      version,
			Readiness:    []api.ReadinessCheck{app.DB.Ping},
			Inboxes:      app.Inboxes,
			Messages:     app.Messages,
			Blobs:        app.Blobs,
			Grants:       app.Grants,
			Users:        app.Users.Users,
			InboxService: app.Inbox,
			SMTP:         smtpInfo,
			Limits:       app.Limits,
			Tokens:       tokens,
			Log:          log,
			Events:       bus,
			Auth:         authn,
			OIDC:         oidcFlow,
		}, mets, cfg.MCP),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	smtpDeps := smtp.Deps{
		Inboxes:      app.Inboxes,
		Messages:     app.Messages,
		Blobs:        app.Blobs,
		Creds:        app.Inbox,
		Log:          log,
		DefaultInbox: defaultInbox,
		Observer:     mets,
		MaxBytes: func(ctx context.Context, in *store.Inbox) (int64, error) {
			v, err := app.Limits.Effective(ctx, in)
			return v.MaxMessageBytes, err
		},
		OnMessage: func(m *store.Message) {
			bus.Publish(events.Event{Kind: events.MessageCreated, InboxID: m.InboxID, MessageID: m.ID, Message: m})
			in, err := app.Inboxes.Get(ctx, m.InboxID)
			if err == nil {
				err = keeper.AfterInsert(ctx, in)
			}
			if err != nil {
				log.Error("retention after insert", "inbox", m.InboxID, "err", err)
			}
		},
	}
	// Open SSE streams would otherwise hold Shutdown until its timeout.
	httpSrv.RegisterOnShutdown(bus.Close)
	smtpCfg := smtp.Config{
		Addr:            cfg.SMTPAddr,
		Domain:          "pigeonbox",
		MaxMessageBytes: cfg.SMTPMaxMessageBytes,
		RequireTLS:      cfg.SMTPRequireTLS,
	}
	switch {
	case cfg.SMTPTLSCert != "":
		smtpCfg.TLS, err = smtp.LoadTLS(cfg.SMTPTLSCert, cfg.SMTPTLSKey)
	case cfg.SMTPTLSSelfSigned:
		var fp string
		smtpCfg.TLS, fp, err = smtp.SelfSignedTLS("localhost", "127.0.0.1", "::1")
		if err == nil {
			log.Info("smtp STARTTLS with self-signed certificate", "sha256", fp)
		}
	}
	if err != nil {
		_, _ = httpLn.Close(), smtpLn.Close()
		return err
	}
	smtpSrv := smtp.New(smtpCfg, smtpDeps)
	if ready != nil {
		ready(Running{App: app, HTTPAddr: httpLn.Addr().String(), SMTPAddr: smtpLn.Addr().String()})
	}

	errc := make(chan error, 2)
	go func() {
		log.Info("http listening", "addr", httpLn.Addr().String())
		if err := httpSrv.Serve(httpLn); !errors.Is(err, http.ErrServerClosed) {
			errc <- fmt.Errorf("http: %w", err)
			return
		}
		errc <- nil
	}()
	go func() {
		if err := smtpSrv.Serve(smtpLn); err != nil {
			errc <- fmt.Errorf("smtp: %w", err)
			return
		}
		errc <- nil
	}()

	var runErr error
	select {
	case runErr = <-errc:
		// One listener failed: shut down the other.
	case <-ctx.Done():
	}

	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	shutdownErr := errors.Join(httpSrv.Shutdown(sctx), smtpSrv.Shutdown(sctx))
	return errors.Join(runErr, shutdownErr)
}

// seedAdmins applies PIGEONBOX_ADMIN_EMAILS. It is idempotent, so running it
// at every start (or on several replicas) is safe.
func seedAdmins(ctx context.Context, svc *users.Service, emails []string, log *slog.Logger) error {
	for _, email := range emails {
		u, res, err := svc.EnsureAdmin(ctx, email)
		if err != nil {
			return fmt.Errorf("admin-emails: %w", err)
		}
		if res != users.Unchanged {
			log.Info("admin user "+string(res), "email", u.Email, "pending", u.Pending())
		}
		if !u.Active {
			log.Warn("admin from admin-emails is deactivated and cannot log in", "email", u.Email)
		}
	}
	return nil
}

// purgeSessions deletes expired sessions hourly until ctx is done. Idempotent,
// so concurrent runs (several replicas) are harmless.
func purgeSessions(ctx context.Context, s *auth.Sessions, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := s.Purge(ctx); err != nil && ctx.Err() == nil {
			log.Warn("purge expired sessions", "err", err)
		} else if n > 0 {
			log.Debug("purged expired sessions", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
