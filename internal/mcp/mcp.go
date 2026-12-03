// Package mcp serves pigeonbox to AI agents over the Model Context Protocol
// (Streamable HTTP at /mcp). Callers authenticate with a personal API token
// and get the same inbox access as through the REST API. Every tool is
// read-only: agents list and read caught mail and wait for new messages.
package mcp

import (
	"log/slog"
	"net/http"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Path is where the MCP endpoint is mounted.
const Path = "/mcp"

// Deps are what the tools need.
type Deps struct {
	Version  string
	Inboxes  store.InboxStore
	Messages store.MessageStore
	Blobs    store.BlobStore
	Grants   store.GrantStore
	// Auth resolves callers. Nil refuses every request.
	Auth *auth.Authenticator
	// Events wakes wait_for_message; nil means it only sees stored mail.
	Events *events.Bus
	Log    *slog.Logger
	// MaxWait caps wait_for_message (default 2 minutes).
	MaxWait time.Duration
}

func (d Deps) logger() *slog.Logger {
	if d.Log != nil {
		return d.Log
	}
	return slog.Default()
}

// Handler returns the MCP endpoint. Each request gets a server bound to the
// caller's access, so tools never see inboxes the caller cannot view.
func Handler(d Deps) http.Handler {
	if d.MaxWait <= 0 {
		d.MaxWait = 2 * time.Minute
	}
	cache := sdk.NewSchemaCache()
	h := sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		return newServer(d, authz.FromContext(r.Context()), cache)
	}, &sdk.StreamableHTTPOptions{
		// No session state: works behind any load balancer and keeps the
		// per-request access binding simple.
		Stateless:    true,
		JSONResponse: true,
		Logger:       d.logger(),
		// The SDK rejects localhost connections with a foreign Host header
		// (DNS rebinding). That would also break a reverse proxy on the same
		// host, and a required API token already defeats rebinding; only
		// auth=none, where no token is needed, keeps the check.
		DisableLocalhostProtection: d.Auth != nil && d.Auth.Mode != auth.ModeNone,
	})
	return authenticate(d, h)
}

func newServer(d Deps, access *authz.Access, cache *sdk.SchemaCache) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "pigeonbox", Title: "pigeonbox", Version: d.Version}, &sdk.ServerOptions{
		Instructions: "pigeonbox catches emails sent by apps under test. Use list_inboxes to find an inbox, " +
			"wait_for_message to wait for an email your action triggers (e.g. sign-up, password reset), " +
			"then get_message to read it; its links field lists the URLs of the email.",
		SchemaCache: cache,
	})
	registerTools(s, &tools{d: d, access: access})
	return s
}
