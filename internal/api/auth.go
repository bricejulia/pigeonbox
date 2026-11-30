package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/bricejulia/pigeonbox/internal/auth"
)

// publicKey in Operation.Metadata marks an operation callable anonymously.
const publicKey = "public"

// sessionScheme is the OpenAPI security scheme of cookie sessions.
const sessionScheme = "session"

func public(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[publicKey] = true
	return op
}

// authenticate resolves the caller of every operation and rejects anonymous
// calls to non-public operations with 401.
func authenticate(a huma.API, d Deps) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		var p *auth.Principal
		if d.Auth != nil {
			r, _ := humago.Unwrap(ctx)
			var err error
			if p, err = d.Auth.Authenticate(r); err != nil {
				d.logger().ErrorContext(ctx.Context(), "authenticate", "err", err)
				_ = huma.WriteErr(a, ctx, http.StatusInternalServerError, "internal error")
				return
			}
		}
		if p != nil {
			ctx = huma.WithContext(ctx, auth.WithPrincipal(ctx.Context(), p))
		} else if pub, _ := ctx.Operation().Metadata[publicKey].(bool); !pub {
			_ = huma.WriteErr(a, ctx, http.StatusUnauthorized, "login required")
			return
		}
		next(ctx)
	}
}

// documentSecurity declares the session cookie in the spec and marks every
// non-public operation as requiring it.
func documentSecurity(a huma.API) {
	spec := a.OpenAPI()
	if spec.Components.SecuritySchemes == nil {
		spec.Components.SecuritySchemes = map[string]*huma.SecurityScheme{}
	}
	spec.Components.SecuritySchemes[sessionScheme] = &huma.SecurityScheme{
		Type: "apiKey", In: "cookie", Name: auth.CookieName,
		Description: "Session cookie set by the OIDC login.",
	}
	for _, item := range spec.Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			if pub, _ := op.Metadata[publicKey].(bool); !pub {
				op.Security = []map[string][]string{{sessionScheme: {}}}
			}
		}
	}
}

// Me describes the logged-in user.
type Me struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role" enum:"admin,member"`
	AuthMode string `json:"authMode" enum:"oidc,none" doc:"none = development mode, login disabled"`
}

type meOutput struct{ Body Me }

type logoutOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

func registerAuth(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/auth/me",
		Summary:     "Get the logged-in user",
		Description: "401 when not logged in.",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		p := auth.FromContext(ctx)
		mode := auth.ModeOIDC
		if p.Dev {
			mode = auth.ModeNone
		}
		return &meOutput{Body: Me{
			ID: p.User.ID, Email: p.User.Email, Name: p.User.Name,
			Role: string(p.User.Role), AuthMode: string(mode),
		}}, nil
	})

	huma.Register(a, public(huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          Prefix + "/v1/auth/logout",
		Summary:       "Log out",
		Description:   "Ends the current session and clears the cookie. Idempotent.",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
	}), func(ctx context.Context, in *struct {
		Session string `cookie:"pigeonbox_session"`
	},
	) (*logoutOutput, error) {
		if d.Auth == nil || d.Auth.Sessions == nil {
			return &logoutOutput{}, nil
		}
		if err := d.Auth.Sessions.Revoke(ctx, in.Session); err != nil {
			return nil, huma.Error500InternalServerError("logout", err)
		}
		return &logoutOutput{SetCookie: d.Auth.ClearCookie()}, nil
	})
}

type loginInput struct {
	ReturnTo string `query:"return_to" doc:"Path to open after login (same origin only)"`
}

type callbackInput struct {
	Code        string `query:"code"`
	State       string `query:"state"`
	Error       string `query:"error" doc:"Set by the provider when the user cancels or is refused"`
	LoginCookie string `cookie:"pigeonbox_login"`
}

type redirectOutput struct {
	Status    int
	Location  string        `header:"Location"`
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

func redirect(to string, cookies ...http.Cookie) *redirectOutput {
	return &redirectOutput{Status: http.StatusFound, Location: to, SetCookie: cookies}
}

// loginFailed sends the browser back to the UI, which explains the code.
func loginFailed(code string, cookies ...http.Cookie) *redirectOutput {
	return redirect("/?login_error="+code, cookies...)
}

func registerLogin(a huma.API, d Deps) {
	huma.Register(a, public(huma.Operation{
		OperationID: "login",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/auth/login",
		Summary:     "Start OIDC login",
		Description: "Redirects to the identity provider (Authorization Code + PKCE). Open in the browser, not with fetch.",
		Tags:        []string{"Auth"},
		Responses:   map[string]*huma.Response{"302": {Description: "Redirect to the identity provider"}},
	}), func(ctx context.Context, in *loginInput) (*redirectOutput, error) {
		if d.OIDC == nil {
			return redirect(auth.SafeReturnTo(in.ReturnTo)), nil
		}
		url, cookie, err := d.OIDC.Begin(ctx, in.ReturnTo)
		if err != nil {
			d.logger().ErrorContext(ctx, "start login", "err", err)
			return loginFailed("provider_unavailable"), nil
		}
		return redirect(url, cookie), nil
	})

	huma.Register(a, public(huma.Operation{
		OperationID: "login-callback",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/auth/callback",
		Summary:     "OIDC redirect URI",
		Description: "Register `<base-url>/api/v1/auth/callback` at the provider. Only invited users can log in; " +
			"refusals redirect to `/?login_error=<code>`.",
		Tags:      []string{"Auth"},
		Responses: map[string]*huma.Response{"302": {Description: "Back to the app"}},
	}), func(ctx context.Context, in *callbackInput) (*redirectOutput, error) {
		if d.OIDC == nil || d.Auth == nil {
			return redirect("/"), nil
		}
		clear := d.OIDC.ClearLoginCookie()
		if in.Error != "" {
			return loginFailed("provider_error", clear), nil
		}
		claims, returnTo, err := d.OIDC.Finish(ctx, in.LoginCookie, in.State, in.Code)
		if errors.Is(err, auth.ErrLoginState) {
			return loginFailed("expired", clear), nil
		}
		if err != nil {
			d.logger().WarnContext(ctx, "login callback", "err", err)
			return loginFailed("failed", clear), nil
		}
		u, err := auth.MatchUser(ctx, d.Auth.Sessions.Users, claims, time.Now())
		var refused *auth.LoginError
		if errors.As(err, &refused) {
			d.logger().InfoContext(ctx, "login refused", "code", refused.Code, "email", claims.Email, "subject", claims.Subject)
			return loginFailed(refused.Code, clear), nil
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("login", err)
		}
		token, expires, err := d.Auth.Sessions.Create(ctx, u.ID)
		if err != nil {
			return nil, huma.Error500InternalServerError("create session", err)
		}
		d.logger().InfoContext(ctx, "login", "user", u.Email)
		return redirect(returnTo, clear, d.Auth.SessionCookie(token, expires)), nil
	})
}
