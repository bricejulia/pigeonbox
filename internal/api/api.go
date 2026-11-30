// Package api defines the pigeonbox HTTP API using Huma.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Prefix is the path prefix of every API route.
const Prefix = "/api"

// ReadinessCheck reports whether a dependency is ready to serve traffic.
type ReadinessCheck func(ctx context.Context) error

// Deps are the dependencies operations need. Fields grow as features land.
type Deps struct {
	Version   string
	Readiness []ReadinessCheck
	Inboxes   store.InboxStore
	Messages  store.MessageStore
	Blobs     store.BlobStore
	Grants    store.GrantStore
	Users     store.UserStore
	// InboxService creates inboxes with SMTP credentials.
	InboxService *inbox.Service
	// Tokens issues personal API tokens.
	Tokens *auth.Tokens
	// Limits resolves default and per-inbox limits.
	Limits *limits.Service
	// SMTP is shown in inbox SMTP settings.
	SMTP SMTPInfo
	Log  *slog.Logger
	// Auth resolves callers. Nil means every non-public operation is refused.
	Auth *auth.Authenticator
	// OIDC runs the login flow; nil when auth is disabled.
	OIDC *auth.OIDC
	// Events receives message changes made through the API; nil drops them.
	Events *events.Bus
}

func (d Deps) logger() *slog.Logger {
	if d.Log != nil {
		return d.Log
	}
	return slog.Default()
}

// Config returns the Huma configuration for pigeonbox.
func Config(version string) huma.Config {
	c := huma.DefaultConfig("pigeonbox", version)
	c.Info.Description = "Self-hosted email sandbox with multiple inboxes and per-user access."
	c.OpenAPIPath = Prefix + "/openapi"
	c.DocsPath = Prefix + "/docs"
	c.SchemasPath = Prefix + "/schemas"
	return c
}

// New registers all operations on mux and returns the API.
func New(mux *http.ServeMux, d Deps) huma.API {
	a := humago.New(mux, Config(d.Version))
	a.UseMiddleware(authenticate(a, d), authorize(a, d))
	registerHealth(a, d)
	registerMeta(a, d)
	registerMessages(a, d)
	registerMessageDetail(a, d)
	registerMessageBodies(a, d)
	registerMessageDownloads(a, d)
	registerMessageManagement(a, d)
	registerInboxes(a, d)
	registerInboxCRUD(a, d)
	registerSMTPSettings(a, d)
	registerLimits(a, d)
	registerTokens(a, d)
	registerEvents(a, d)
	registerAuth(a, d)
	registerLogin(a, d)
	registerMembers(a, d)
	registerUsers(a, d)
	documentSecurity(a)
	return a
}

// Status is the body of probe responses.
type Status struct {
	Status string `json:"status" example:"ok"`
}

type statusOutput struct{ Body Status }

func ok() *statusOutput { return &statusOutput{Body: Status{Status: "ok"}} }

func registerHealth(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "healthz",
		Method:      http.MethodGet,
		Path:        "/healthz",
		Summary:     "Liveness probe",
		Hidden:      true,
	}, func(context.Context, *struct{}) (*statusOutput, error) {
		return ok(), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "readyz",
		Method:      http.MethodGet,
		Path:        "/readyz",
		Summary:     "Readiness probe",
		Hidden:      true,
	}, func(ctx context.Context, _ *struct{}) (*statusOutput, error) {
		var errs []error
		for _, check := range d.Readiness {
			errs = append(errs, check(ctx))
		}
		if err := errors.Join(errs...); err != nil {
			return nil, huma.Error503ServiceUnavailable("not ready", err)
		}
		return ok(), nil
	})
}

// Version describes the running server.
type Version struct {
	Version string `json:"version" example:"v0.1.0" doc:"Server version"`
}

type versionOutput struct{ Body Version }

func registerMeta(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-version",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/version",
		Summary:     "Get server version",
		Tags:        []string{"Meta"},
	}, func(context.Context, *struct{}) (*versionOutput, error) {
		return &versionOutput{Body: Version{Version: d.Version}}, nil
	})
}
