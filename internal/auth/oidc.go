package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// LoginCookieName holds the encrypted state of a login in progress.
const LoginCookieName = "pigeonbox_login"

// loginTTL bounds how long a user may stay at the identity provider.
const loginTTL = 10 * time.Minute

// OIDC runs the Authorization Code flow with PKCE, state and nonce. Login
// state lives in an encrypted cookie, so no server-side state is needed.
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the public callback URL registered at the provider.
	RedirectURL string
	Scopes      []string
	// Box encrypts the login cookie.
	Box *secret.Box
	// CookiePath scopes the login cookie to the auth endpoints.
	CookiePath string
	Secure     bool

	mu       sync.Mutex
	provider *oidc.Provider
}

// Claims are the ID token claims pigeonbox uses.
type Claims struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

type loginState struct {
	State    string    `json:"s"`
	Nonce    string    `json:"n"`
	Verifier string    `json:"v"`
	ReturnTo string    `json:"r"`
	Expires  time.Time `json:"e"`
}

// providerFor discovers the provider lazily, so pigeonbox starts even when
// the identity provider is briefly unreachable; failures are retried at the
// next login.
func (o *OIDC) providerFor(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	p, err := oidc.NewProvider(ctx, o.Issuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery for %s: %w", o.Issuer, err)
	}
	o.provider = p
	return p, nil
}

func (o *OIDC) config(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: o.ClientID, ClientSecret: o.ClientSecret, RedirectURL: o.RedirectURL,
		Endpoint: p.Endpoint(), Scopes: o.Scopes,
	}
}

func random() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// SafeReturnTo keeps only same-origin absolute paths, against open redirects.
func SafeReturnTo(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") || strings.ContainsAny(p, "\r\n") {
		return "/"
	}
	return p
}

// Begin returns the provider URL to redirect to and the login cookie.
func (o *OIDC) Begin(ctx context.Context, returnTo string) (string, http.Cookie, error) {
	p, err := o.providerFor(ctx)
	if err != nil {
		return "", http.Cookie{}, err
	}
	st := loginState{
		State: random(), Nonce: random(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: SafeReturnTo(returnTo), Expires: time.Now().Add(loginTTL),
	}
	plain, err := json.Marshal(st)
	if err != nil {
		return "", http.Cookie{}, err
	}
	cookie := http.Cookie{ //nolint:gosec // G124: Secure is configurable, HttpOnly and SameSite are set
		Name: LoginCookieName, Value: base64.RawURLEncoding.EncodeToString(o.Box.Encrypt(plain)),
		Path: o.CookiePath, MaxAge: int(loginTTL.Seconds()),
		HttpOnly: true, Secure: o.Secure, SameSite: http.SameSiteLaxMode,
	}
	url := o.config(p).AuthCodeURL(st.State, oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier))
	return url, cookie, nil
}

// ClearLoginCookie deletes the login cookie.
func (o *OIDC) ClearLoginCookie() http.Cookie {
	return http.Cookie{ //nolint:gosec // G124: same attributes as Begin
		Name: LoginCookieName, Path: o.CookiePath, MaxAge: -1,
		HttpOnly: true, Secure: o.Secure, SameSite: http.SameSiteLaxMode,
	}
}

// ErrLoginState means the callback does not match a login started here
// (missing/expired cookie, wrong state): restart the login.
var ErrLoginState = errors.New("login state invalid or expired")

// Finish validates the callback and returns the verified claims and the
// return path chosen at Begin.
func (o *OIDC) Finish(ctx context.Context, cookieValue, state, code string) (*Claims, string, error) {
	sealed, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil || cookieValue == "" {
		return nil, "", ErrLoginState
	}
	plain, err := o.Box.Decrypt(sealed)
	if err != nil {
		return nil, "", ErrLoginState
	}
	var st loginState
	if err := json.Unmarshal(plain, &st); err != nil || st.State != state || time.Now().After(st.Expires) {
		return nil, "", ErrLoginState
	}
	p, err := o.providerFor(ctx)
	if err != nil {
		return nil, "", err
	}
	tok, err := o.config(p).Exchange(ctx, code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return nil, "", fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return nil, "", errors.New("token response has no id_token")
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: o.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, "", fmt.Errorf("verify id_token: %w", err)
	}
	if idt.Nonce != st.Nonce {
		return nil, "", errors.New("id_token nonce mismatch")
	}
	var c struct {
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idt.Claims(&c); err != nil {
		return nil, "", fmt.Errorf("id_token claims: %w", err)
	}
	return &Claims{
		Issuer: idt.Issuer, Subject: idt.Subject, Email: c.Email,
		// Some providers send "true" as a string.
		EmailVerified: c.EmailVerified == true || c.EmailVerified == "true",
		Name:          c.Name,
	}, st.ReturnTo, nil
}

// LoginError is a refused login, shown to the user by its Code.
type LoginError struct{ Code string }

func (e *LoginError) Error() string { return "login refused: " + e.Code }

// Login refusal codes.
const (
	CodeNotInvited       = "not_invited"
	CodeDeactivated      = "deactivated"
	CodeEmailUnverified  = "email_unverified"
	CodeIdentityMismatch = "identity_mismatch"
)

// MatchUser finds the invited user for verified claims and records the
// login. Known identities match on issuer+subject (survives an email change
// at the provider); first logins match on the verified email.
func MatchUser(ctx context.Context, users store.UserStore, c *Claims, now time.Time) (*store.User, error) {
	u, err := users.GetByOIDC(ctx, c.Issuer, c.Subject)
	if errors.Is(err, store.ErrNotFound) {
		if c.Email == "" || !c.EmailVerified {
			return nil, &LoginError{Code: CodeEmailUnverified}
		}
		u, err = users.GetByEmail(ctx, c.Email)
		if errors.Is(err, store.ErrNotFound) {
			return nil, &LoginError{Code: CodeNotInvited}
		}
	}
	if err != nil {
		return nil, err
	}
	if !u.Active {
		return nil, &LoginError{Code: CodeDeactivated}
	}
	err = users.RecordLogin(ctx, u.ID, c.Issuer, c.Subject, c.Name, now)
	if errors.Is(err, store.ErrConflict) {
		return nil, &LoginError{Code: CodeIdentityMismatch}
	}
	if err != nil {
		return nil, err
	}
	return users.Get(ctx, u.ID)
}
