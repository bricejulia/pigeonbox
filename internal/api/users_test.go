package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestUsersAPI(t *testing.T) {
	ae := newAccessEnv(t)
	// Make the env's first user (alice) an admin with a session.
	alice, _ := ae.deps.Users.GetByEmail(t.Context(), "alice@x.test")
	alice.Role = store.RoleAdmin
	_ = ae.deps.Users.Update(t.Context(), alice)
	tok, exp, _ := ae.deps.Auth.Sessions.Create(t.Context(), alice.ID)
	admin := ae.deps.Auth.SessionCookie(tok, exp)

	if rec := ae.call("GET", "/api/v1/users", "", ae.manager); rec.Code != http.StatusForbidden {
		t.Fatalf("member lists users: %d", rec.Code)
	}

	staging := ae.stagingMsg.InboxID
	rec := ae.call("POST", "/api/v1/users",
		`{"email":"New@x.test","name":"Newt","grants":[{"inboxId":"`+staging+`","role":"viewer"}]}`, &admin)
	var created User
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if rec.Code != http.StatusCreated || created.Email != "new@x.test" || created.Role != "member" || created.Status != "pending" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	roles, _ := ae.deps.Grants.ForUser(t.Context(), created.ID)
	if roles[staging] != store.InboxViewer {
		t.Fatalf("initial grant: %v", roles)
	}
	if rec := ae.call("POST", "/api/v1/users", `{"email":"new@x.test"}`, &admin); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d", rec.Code)
	}
	if rec := ae.call("POST", "/api/v1/users", `{"email":"x@x.test","grants":[{"inboxId":"nope","role":"viewer"}]}`, &admin); rec.Code != 422 {
		t.Fatalf("bad inbox: %d", rec.Code)
	}
	if _, err := ae.deps.Users.GetByEmail(t.Context(), "x@x.test"); err == nil {
		t.Fatal("user created despite bad grant")
	}

	rec = ae.call("GET", "/api/v1/users", "", &admin)
	var list UserList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Users) != 5 {
		t.Fatalf("list: %s", rec.Body)
	}

	// Deactivating the viewer ends their session immediately.
	v, _ := ae.deps.Users.GetByEmail(t.Context(), "v@x.test")
	rec = ae.call("PATCH", "/api/v1/users/"+v.ID, `{"active":false}`, &admin)
	if rec.Code != 200 || !json.Valid(rec.Body.Bytes()) || ae.call("GET", "/api/v1/inboxes", "", ae.viewer).Code != http.StatusUnauthorized {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body)
	}
	var vu User
	_ = json.Unmarshal(rec.Body.Bytes(), &vu)
	if vu.Status != "deactivated" {
		t.Fatalf("status: %+v", vu)
	}

	// Last active admin is protected, also against self-demotion.
	if rec := ae.call("PATCH", "/api/v1/users/"+alice.ID, `{"role":"member"}`, &admin); rec.Code != http.StatusConflict {
		t.Fatalf("self demote: %d", rec.Code)
	}
	if rec := ae.call("DELETE", "/api/v1/users/"+alice.ID, "", &admin); rec.Code != http.StatusConflict {
		t.Fatalf("delete last admin: %d", rec.Code)
	}
	if rec := ae.call("DELETE", "/api/v1/users/"+created.ID, "", &admin); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := ae.call("DELETE", "/api/v1/users/"+created.ID, "", &admin); rec.Code != http.StatusNotFound {
		t.Fatalf("delete again: %d", rec.Code)
	}
}
