package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

// oidcEnv is newEnv with real session authentication and one user.
func oidcEnv(t *testing.T) (*env, *auth.Authenticator, *store.User) {
	t.Helper()
	e := newEnv(t)
	db, err := sqlite.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	users := sqlite.NewUserStore(db)
	u := &store.User{Email: "alice@x.test", Name: "Alice", Active: true}
	if err := users.Create(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	a := &auth.Authenticator{Mode: auth.ModeOIDC, Sessions: &auth.Sessions{Store: sqlite.NewSessionStore(db), Users: users}}
	e.deps.Auth = a
	mux := http.NewServeMux()
	New(mux, e.deps)
	e.handler = mux
	return e, a, u
}

func (e *env) withCookie(method, path string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestAuthRequired(t *testing.T) {
	e, a, u := oidcEnv(t)

	for _, path := range []string{"/api/v1/inboxes", "/api/v1/inboxes/" + e.inbox.ID + "/messages", "/api/v1/events", "/api/v1/auth/me"} {
		if rec := e.withCookie(http.MethodGet, path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", path, rec.Code)
		}
	}
	for _, path := range []string{"/healthz", "/readyz", "/api/v1/version", "/api/openapi.json"} {
		if rec := e.withCookie(http.MethodGet, path, nil); rec.Code != http.StatusOK {
			t.Errorf("public %s: %d", path, rec.Code)
		}
	}
	bogus := &http.Cookie{Name: auth.CookieName, Value: "forged"}
	if rec := e.withCookie(http.MethodGet, "/api/v1/inboxes", bogus); rec.Code != http.StatusUnauthorized {
		t.Fatalf("forged cookie: %d", rec.Code)
	}

	token, exp, err := a.Sessions.Create(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := a.SessionCookie(token, exp)
	if rec := e.withCookie(http.MethodGet, "/api/v1/inboxes", &c); rec.Code != http.StatusOK {
		t.Fatalf("with session: %d %s", rec.Code, rec.Body)
	}
	rec := e.withCookie(http.MethodGet, "/api/v1/auth/me", &c)
	var me Me
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil || me.Email != "alice@x.test" || me.Role != "member" || me.AuthMode != "oidc" {
		t.Fatalf("me: %s", rec.Body)
	}

	rec = e.withCookie(http.MethodPost, "/api/v1/auth/logout", &c)
	if rec.Code != http.StatusNoContent || rec.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("logout: %d %v", rec.Code, rec.Header())
	}
	if rec := e.withCookie(http.MethodGet, "/api/v1/inboxes", &c); rec.Code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", rec.Code)
	}
	if rec := e.withCookie(http.MethodPost, "/api/v1/auth/logout", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("anonymous logout: %d", rec.Code)
	}
}

func TestDevModeMe(t *testing.T) {
	e := newEnv(t)
	var me Me
	e.getJSON("/api/v1/auth/me", http.StatusOK, &me)
	if me.AuthMode != "none" || me.Role != "admin" {
		t.Fatalf("%+v", me)
	}
}

func TestSecurityDocumented(t *testing.T) {
	spec := New(http.NewServeMux(), Deps{}).OpenAPI()
	if spec.Components.SecuritySchemes[sessionScheme] == nil {
		t.Fatal("scheme missing")
	}
	if len(spec.Paths["/api/v1/inboxes"].Get.Security) != 1 {
		t.Fatal("protected op lacks security")
	}
	if spec.Paths["/api/v1/version"].Get.Security != nil {
		t.Fatal("public op marked secured")
	}
}
