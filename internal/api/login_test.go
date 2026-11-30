package api

import (
	"bytes"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/auth/oidctest"
	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
)

type loginEnv struct {
	*env
	idp   *oidctest.Provider
	srv   *httptest.Server
	users store.UserStore
}

func newLoginEnv(t *testing.T) *loginEnv {
	t.Helper()
	e, a, _ := oidcEnv(t)
	idp := oidctest.New(t, "pigeonbox")
	box, _ := secret.New(bytes.Repeat([]byte{7}, secret.KeySize))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	e.deps.OIDC = &auth.OIDC{
		Issuer: idp.URL, ClientID: "pigeonbox", ClientSecret: "s3cret",
		RedirectURL: srv.URL + "/api/v1/auth/callback", Scopes: []string{"openid", "email", "profile"},
		Box: box, CookiePath: "/api/v1/auth",
	}
	New(mux, e.deps)
	e.handler = mux
	return &loginEnv{env: e, idp: idp, srv: srv, users: a.Sessions.Users}
}

// login runs the browser flow and returns the final app URL and the client.
func (l *loginEnv) login(t *testing.T, returnTo string) (*url.URL, *http.Client) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	res, err := c.Get(l.srv.URL + "/api/v1/auth/login?return_to=" + url.QueryEscape(returnTo))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.Request.URL, c
}

func (l *loginEnv) status(t *testing.T, c *http.Client, path string) int {
	t.Helper()
	res, err := c.Get(l.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func TestLoginInvitedUser(t *testing.T) {
	l := newLoginEnv(t)
	l.idp.LoginAs(oidctest.User{Subject: "sub-alice", Email: "ALICE@x.test", EmailVerified: true, Name: "Alice Liddell"})

	final, c := l.login(t, "/inboxes/abc")
	if final.Path != "/inboxes/abc" || final.Query().Get("login_error") != "" {
		t.Fatalf("landed on %s", final)
	}
	if code := l.status(t, c, "/api/v1/inboxes"); code != http.StatusOK {
		t.Fatalf("session not usable: %d", code)
	}
	u, err := l.users.GetByEmail(t.Context(), "alice@x.test")
	if err != nil || u.OIDCSubject != "sub-alice" || u.OIDCIssuer != l.idp.URL || u.Name != "Alice Liddell" || u.LastLoginAt == nil {
		t.Fatalf("user not linked: %+v %v", u, err)
	}

	// Email changed at the provider: still the same user, matched by subject.
	l.idp.LoginAs(oidctest.User{Subject: "sub-alice", Email: "alice@new.test", EmailVerified: true})
	if final, _ := l.login(t, "/"); final.Query().Get("login_error") != "" {
		t.Fatalf("relogin after email change: %s", final)
	}
}

func TestLoginRefusals(t *testing.T) {
	l := newLoginEnv(t)
	l.idp.LoginAs(oidctest.User{Subject: "sub-alice", Email: "alice@x.test", EmailVerified: "true"})
	if final, _ := l.login(t, "/"); final.Query().Get("login_error") != "" {
		t.Fatalf("string email_verified accepted: %s", final)
	}

	for name, tc := range map[string]struct {
		user oidctest.User
		code string
	}{
		"uninvited":   {oidctest.User{Subject: "sub-eve", Email: "eve@x.test", EmailVerified: true}, auth.CodeNotInvited},
		"unverified":  {oidctest.User{Subject: "sub-x", Email: "alice@x.test", EmailVerified: false}, auth.CodeEmailUnverified},
		"no claim":    {oidctest.User{Subject: "sub-y", Email: "alice@x.test"}, auth.CodeEmailUnverified},
		"other ident": {oidctest.User{Subject: "sub-mallory", Email: "alice@x.test", EmailVerified: true}, auth.CodeIdentityMismatch},
	} {
		l.idp.LoginAs(tc.user)
		final, c := l.login(t, "/")
		if got := final.Query().Get("login_error"); got != tc.code {
			t.Errorf("%s: login_error=%q want %q", name, got, tc.code)
		}
		if code := l.status(t, c, "/api/v1/inboxes"); code != http.StatusUnauthorized {
			t.Errorf("%s: got a session (%d)", name, code)
		}
	}

	u, _ := l.users.GetByEmail(t.Context(), "alice@x.test")
	u.Active = false
	_ = l.users.Update(t.Context(), u)
	l.idp.LoginAs(oidctest.User{Subject: "sub-alice", Email: "alice@x.test", EmailVerified: true})
	if final, _ := l.login(t, "/"); final.Query().Get("login_error") != auth.CodeDeactivated {
		t.Fatalf("deactivated: %s", final)
	}
}

func TestLoginStateChecks(t *testing.T) {
	l := newLoginEnv(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	// Callback without a login in progress (no cookie / forged state).
	res, err := c.Get(l.srv.URL + "/api/v1/auth/callback?code=x&state=y")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.Request.URL.Query().Get("login_error") != "expired" {
		t.Fatalf("forged callback: %s", res.Request.URL)
	}
	// Open redirect attempts fall back to "/".
	for _, bad := range []string{"https://evil.test", "//evil.test", "/\\evil.test"} {
		if got := auth.SafeReturnTo(bad); got != "/" {
			t.Errorf("%q → %q", bad, got)
		}
	}
	// Provider error (user cancelled).
	res, _ = c.Get(l.srv.URL + "/api/v1/auth/callback?error=access_denied")
	_ = res.Body.Close()
	if res.Request.URL.Query().Get("login_error") != "provider_error" {
		t.Fatalf("provider error: %s", res.Request.URL)
	}
}
