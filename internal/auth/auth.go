// Package auth authenticates HTTP requests: server-side sessions behind an
// opaque cookie, or a development mode where everyone is admin.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// Mode selects how users authenticate.
type Mode string

// Modes.
const (
	// ModeOIDC requires login through the OpenID Connect provider.
	ModeOIDC Mode = "oidc"
	// ModeNone disables login: every visitor is an admin. Local development only.
	ModeNone Mode = "none"
)

const (
	// CookieName holds the session token.
	CookieName = "pigeonbox_session"
	// SessionTTL is the sliding session lifetime.
	SessionTTL = 7 * 24 * time.Hour
	// touchEvery limits session writes: expiry slides at most once per interval.
	touchEvery = time.Hour
)

// ErrNoSession means the request carries no valid session.
var ErrNoSession = errors.New("no valid session")

// Principal is the authenticated caller.
type Principal struct {
	User *store.User
	// Token is set when the caller authenticated with an API token.
	Token *store.APIToken
	// Dev is true in ModeNone.
	Dev bool
}

// IsAdmin reports whether the caller has the global admin role.
func (p *Principal) IsAdmin() bool { return p != nil && p.User.Role == store.RoleAdmin }

// DevPrincipal is the caller in ModeNone.
func DevPrincipal() *Principal {
	return &Principal{Dev: true, User: &store.User{
		ID: "dev", Email: "dev@localhost", Name: "Developer", Role: store.RoleAdmin, Active: true,
	}}
}

type ctxKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext returns the caller, or nil when anonymous.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// Sessions creates and resolves server-side sessions.
type Sessions struct {
	Store store.SessionStore
	Users store.UserStore
	// Now defaults to time.Now.
	Now func() time.Time
}

func (s *Sessions) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Create starts a session for userID and returns its cookie token.
func (s *Sessions) Create(ctx context.Context, userID string) (token string, expires time.Time, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	expires = now.Add(SessionTTL)
	err = s.Store.Create(ctx, &store.Session{
		ID: hashToken(token), UserID: userID, CreatedAt: now, LastSeenAt: now, ExpiresAt: expires,
	})
	return token, expires, err
}

// Resolve returns the active user of a session token, sliding its expiry.
// Sessions of deactivated users are deleted.
func (s *Sessions) Resolve(ctx context.Context, token string) (*store.User, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	id := hashToken(token)
	ss, err := s.Store.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if !now.Before(ss.ExpiresAt) {
		_ = s.Store.Delete(ctx, id)
		return nil, ErrNoSession
	}
	u, err := s.Users.Get(ctx, ss.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	if !u.Active {
		_ = s.Store.DeleteForUser(ctx, u.ID)
		return nil, ErrNoSession
	}
	if now.Sub(ss.LastSeenAt) >= touchEvery {
		if err := s.Store.Touch(ctx, id, now, now.Add(SessionTTL)); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("slide session: %w", err)
		}
	}
	return u, nil
}

// Revoke ends the session of token, if any.
func (s *Sessions) Revoke(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.Store.Delete(ctx, hashToken(token))
}

// Purge deletes expired sessions.
func (s *Sessions) Purge(ctx context.Context) (int64, error) {
	return s.Store.DeleteExpired(ctx, s.now())
}

// Authenticator resolves the caller of a request.
type Authenticator struct {
	Mode     Mode
	Sessions *Sessions
	// Tokens resolves Authorization: Bearer pbx_… (nil disables tokens).
	Tokens *Tokens
	// SecureCookies sets the Secure attribute (HTTPS deployments).
	SecureCookies bool
}

// Authenticate returns the caller of r, or nil when anonymous.
func (a *Authenticator) Authenticate(r *http.Request) (*Principal, error) {
	if a.Mode == ModeNone {
		return DevPrincipal(), nil
	}
	if secret, ok := bearer(r.Header.Get("Authorization")); ok {
		if a.Tokens == nil {
			return nil, nil //nolint:nilnil // anonymous is not an error
		}
		u, tok, err := a.Tokens.Resolve(r.Context(), secret)
		if errors.Is(err, ErrInvalidToken) {
			return nil, nil //nolint:nilnil // anonymous is not an error
		}
		if err != nil {
			return nil, err
		}
		return &Principal{User: u, Token: tok}, nil
	}
	c, err := r.Cookie(CookieName)
	if err != nil {
		return nil, nil //nolint:nilnil // anonymous is not an error
	}
	u, err := a.Sessions.Resolve(r.Context(), c.Value)
	if errors.Is(err, ErrNoSession) {
		return nil, nil //nolint:nilnil // anonymous is not an error
	}
	if err != nil {
		return nil, err
	}
	return &Principal{User: u}, nil
}

// SessionCookie returns the cookie that stores token.
func (a *Authenticator) SessionCookie(token string, expires time.Time) http.Cookie {
	// Secure follows the deployment: plain-HTTP localhost setups need it off.
	return http.Cookie{ //nolint:gosec // G124: Secure is configurable, HttpOnly and SameSite are set
		Name: CookieName, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}

// ClearCookie returns a cookie that deletes the session cookie.
func (a *Authenticator) ClearCookie() http.Cookie {
	return http.Cookie{ //nolint:gosec // G124: same attributes as SessionCookie
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}
