package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
)

// Permission is what an operation requires of its caller.
type Permission string

// Permissions. Inbox and message permissions resolve the inbox from the
// {inboxId} path parameter or from the message of the {id} parameter.
const (
	PermPublic        Permission = "public"         // anyone, even anonymous
	PermUser          Permission = "user"           // any logged-in user; results filtered by access
	PermSession       Permission = "session"        // logged in through the browser, not with an API token
	PermAdmin         Permission = "admin"          // global admins
	PermInboxView     Permission = "inbox:view"     // viewer, manager, admin
	PermInboxManage   Permission = "inbox:manage"   // manager, admin
	PermMessageView   Permission = "message:view"   // view on the message's inbox
	PermMessageManage Permission = "message:manage" // manage on the message's inbox
)

// permissions is the single authorization table: every operation must be
// listed (enforced by TestEveryOperationHasPermission; unlisted operations
// are refused at runtime).
var permissions = map[string]Permission{
	"healthz":        PermPublic,
	"readyz":         PermPublic,
	"get-version":    PermPublic,
	"login":          PermPublic,
	"login-callback": PermPublic,
	"logout":         PermPublic,
	"get-me":         PermUser,
	"list-inboxes":   PermUser,
	"stream-events":  PermUser,

	"create-inbox": PermAdmin,
	"get-inbox":    PermInboxView,
	"rename-inbox": PermInboxManage,
	"delete-inbox": PermAdmin,

	"get-inbox-smtp":    PermInboxManage,
	"rotate-inbox-smtp": PermInboxManage,
	"get-inbox-limits":  PermInboxManage,
	"set-inbox-limits":  PermInboxManage,

	"list-tokens":  PermSession,
	"create-token": PermSession,
	"revoke-token": PermSession,

	"get-default-limits": PermAdmin,
	"set-default-limits": PermAdmin,

	"list-messages":         PermInboxView,
	"delete-inbox-messages": PermInboxManage,

	"get-message":            PermMessageView,
	"get-message-text":       PermMessageView,
	"get-message-html":       PermMessageView,
	"get-message-raw":        PermMessageView,
	"get-message-attachment": PermMessageView,
	// Read state is shared and part of reading: viewers may set it.
	"set-message-read": PermMessageView,
	"delete-message":   PermMessageManage,

	"list-inbox-members":  PermInboxManage,
	"add-inbox-member":    PermInboxManage,
	"set-inbox-member":    PermInboxManage,
	"remove-inbox-member": PermInboxManage,

	"list-users":  PermAdmin,
	"create-user": PermAdmin,
	"update-user": PermAdmin,
	"delete-user": PermAdmin,
}

func permissionOf(op *huma.Operation) (Permission, bool) {
	p, ok := permissions[op.OperationID]
	return p, ok
}

// authorize enforces the permission table. Callers without view access get
// the same 404 as for a missing resource, so IDs of other inboxes leak
// nothing; callers who can view but not manage get 403.
func authorize(a huma.API, d Deps) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		perm, ok := permissionOf(ctx.Operation())
		if !ok {
			d.logger().Error("operation has no permission", "operation", ctx.Operation().OperationID)
			_ = huma.WriteErr(a, ctx, http.StatusInternalServerError, "internal error")
			return
		}
		if perm == PermPublic {
			next(ctx)
			return
		}
		p := auth.FromContext(ctx.Context())
		access, err := authz.Load(ctx.Context(), p, d.Grants)
		if err != nil {
			d.logger().ErrorContext(ctx.Context(), "load access", "err", err)
			_ = huma.WriteErr(a, ctx, http.StatusInternalServerError, "internal error")
			return
		}
		ctx = huma.WithContext(ctx, authz.WithAccess(ctx.Context(), access))
		if access.ReadOnly && ctx.Method() != http.MethodGet {
			_ = huma.WriteErr(a, ctx, http.StatusForbidden, "read-only API token")
			return
		}

		var (
			inboxID string
			what    string
			level   authz.Level
		)
		switch perm {
		case PermUser:
			next(ctx)
			return
		case PermSession:
			if p.Token != nil {
				// A leaked token must not be able to mint or list tokens.
				_ = huma.WriteErr(a, ctx, http.StatusForbidden, "manage API tokens from the web UI, not with a token")
				return
			}
			next(ctx)
			return
		case PermAdmin:
			if access.Narrowed() {
				_ = huma.WriteErr(a, ctx, http.StatusForbidden, "admin operations need an unrestricted token or the web UI")
				return
			}
			if !access.Admin {
				_ = huma.WriteErr(a, ctx, http.StatusForbidden, "admin only")
				return
			}
			next(ctx)
			return
		case PermInboxView, PermInboxManage:
			inboxID, what = ctx.Param("inboxId"), "inbox"
		case PermMessageView, PermMessageManage:
			what = "message"
			m, err := d.Messages.Get(ctx.Context(), ctx.Param("id"))
			if err != nil {
				_ = huma.WriteErr(a, ctx, statusOf(storeErr(err, what)), what+" not found")
				return
			}
			inboxID = m.InboxID
		}
		level = authz.View
		if perm == PermInboxManage || perm == PermMessageManage {
			level = authz.Manage
		}
		if !access.Can(inboxID, authz.View) {
			_ = huma.WriteErr(a, ctx, http.StatusNotFound, what+" not found")
			return
		}
		if !access.Can(inboxID, level) {
			_ = huma.WriteErr(a, ctx, http.StatusForbidden, "requires the manager role on this inbox")
			return
		}
		next(ctx)
	}
}

func statusOf(err error) int {
	if se, ok := err.(huma.StatusError); ok { //nolint:errorlint // storeErr returns huma errors directly
		return se.GetStatus()
	}
	return http.StatusInternalServerError
}
