package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func setup(t *testing.T) (*Sessions, *clock, *store.User) {
	t.Helper()
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	users := sqlite.NewUserStore(db)
	u := &store.User{Email: "a@x.test", Active: true}
	if err := users.Create(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.UnixMilli(1_700_000_000_000).UTC()}
	return &Sessions{Store: sqlite.NewSessionStore(db), Users: users, Now: c.now}, c, u
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s, c, u := setup(t)

	token, exp, err := s.Create(ctx, u.ID)
	if err != nil || len(token) < 40 || !exp.Equal(c.t.Add(SessionTTL)) {
		t.Fatalf("create: %q %v %v", token, exp, err)
	}
	if got, err := s.Resolve(ctx, token); err != nil || got.ID != u.ID {
		t.Fatalf("resolve: %v %v", got, err)
	}
	if _, err := s.Resolve(ctx, token+"x"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("wrong token: %v", err)
	}

	// Sliding: activity after 6 days extends to 6+7 days.
	c.t = c.t.Add(6 * 24 * time.Hour)
	if _, err := s.Resolve(ctx, token); err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(6 * 24 * time.Hour)
	if _, err := s.Resolve(ctx, token); err != nil {
		t.Fatalf("slid session expired: %v", err)
	}
	// Idle for more than the TTL: expired and removed.
	c.t = c.t.Add(SessionTTL)
	if _, err := s.Resolve(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("expired: %v", err)
	}

	// Revoke (logout).
	token, _, _ = s.Create(ctx, u.ID)
	if err := s.Revoke(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("revoked: %v", err)
	}
}

func TestDeactivatedUserLosesSessions(t *testing.T) {
	ctx := context.Background()
	s, _, u := setup(t)
	token, _, _ := s.Create(ctx, u.ID)
	other, _, _ := s.Create(ctx, u.ID)
	u.Active = false
	if err := s.Users.Update(ctx, u); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("deactivated: %v", err)
	}
	// All of the user's sessions were deleted, not just this one.
	u.Active = true
	_ = s.Users.Update(ctx, u)
	if _, err := s.Resolve(ctx, other); !errors.Is(err, ErrNoSession) {
		t.Fatalf("other session survived: %v", err)
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	s, c, u := setup(t)
	_, _, _ = s.Create(ctx, u.ID)
	c.t = c.t.Add(SessionTTL + time.Second)
	_, _, _ = s.Create(ctx, u.ID)
	if n, err := s.Purge(ctx); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
}

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()
	s, _, u := setup(t)
	a := &Authenticator{Mode: ModeOIDC, Sessions: s, SecureCookies: true}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if p, err := a.Authenticate(req); p != nil || err != nil {
		t.Fatalf("anonymous: %v %v", p, err)
	}
	token, exp, _ := s.Create(ctx, u.ID)
	c := a.SessionCookie(token, exp)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags: %+v", c)
	}
	req.AddCookie(&c)
	if p, err := a.Authenticate(req); err != nil || p.User.ID != u.ID || p.Dev {
		t.Fatalf("session: %+v %v", p, err)
	}

	dev := &Authenticator{Mode: ModeNone}
	if p, _ := dev.Authenticate(httptest.NewRequest(http.MethodGet, "/", nil)); !p.Dev || !p.IsAdmin() {
		t.Fatalf("dev: %+v", p)
	}
}
