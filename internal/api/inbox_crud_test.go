package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func adminCookie(t *testing.T, ae *accessEnv) *http.Cookie {
	t.Helper()
	u := &store.User{Email: "root@x.test", Role: store.RoleAdmin, Active: true}
	if err := ae.deps.Users.Create(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	tok, exp, _ := ae.deps.Auth.Sessions.Create(t.Context(), u.ID)
	c := ae.deps.Auth.SessionCookie(tok, exp)
	return &c
}

func TestInboxCRUD(t *testing.T) {
	ae := newAccessEnv(t)
	admin := adminCookie(t, ae)
	staging := ae.stagingMsg.InboxID

	if rec := ae.call("POST", "/api/v1/inboxes", `{"name":"QA"}`, ae.manager); rec.Code != http.StatusForbidden {
		t.Fatalf("member creates: %d", rec.Code)
	}
	rec := ae.call("POST", "/api/v1/inboxes", `{"name":"  QA  "}`, admin)
	var created InboxDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if rec.Code != http.StatusCreated || created.Name != "QA" || created.Role != "manager" || created.ID == "" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if in, err := ae.deps.Inboxes.Get(t.Context(), created.ID); err != nil || in.SMTPUsername == "" || len(in.SMTPPasswordEnc) == 0 {
		t.Fatalf("credentials not generated: %+v %v", in, err)
	}
	if rec := ae.call("POST", "/api/v1/inboxes", `{"name":""}`, admin); rec.Code != 422 {
		t.Fatalf("empty name: %d", rec.Code)
	}

	// get: viewers can, outsiders get 404.
	rec = ae.call("GET", "/api/v1/inboxes/"+staging, "", ae.viewer)
	var got InboxDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Name != "Staging" || got.Role != "viewer" || got.UnreadCount != 1 {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("GET", "/api/v1/inboxes/"+staging, "", ae.ou); rec.Code != 404 {
		t.Fatalf("outsider get: %d", rec.Code)
	}

	// rename: managers yes, viewers no.
	if rec := ae.call("PATCH", "/api/v1/inboxes/"+staging, `{"name":"Staging EU"}`, ae.viewer); rec.Code != 403 {
		t.Fatalf("viewer rename: %d", rec.Code)
	}
	if rec := ae.call("PATCH", "/api/v1/inboxes/"+staging, `{"name":"   "}`, ae.manager); rec.Code != 422 {
		t.Fatalf("blank rename: %d", rec.Code)
	}
	rec = ae.call("PATCH", "/api/v1/inboxes/"+staging, `{"name":"Staging EU"}`, ae.manager)
	if rec.Code != 200 || ae.inboxNames(ae.viewer)["Staging EU"] != "viewer" {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}

	// delete: admin only; cascades messages, blobs, grants.
	if rec := ae.call("DELETE", "/api/v1/inboxes/"+staging, "", ae.manager); rec.Code != 403 {
		t.Fatalf("manager delete: %d", rec.Code)
	}
	if rec := ae.call("DELETE", "/api/v1/inboxes/"+staging, "", admin); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if _, err := ae.deps.Messages.Get(t.Context(), ae.stagingMsg.ID); err == nil {
		t.Fatal("messages survive inbox")
	}
	if _, err := ae.deps.Blobs.Get(t.Context(), ae.stagingMsg.BlobKey); err == nil {
		t.Fatal("blob survives inbox")
	}
	if got := ae.inboxNames(ae.viewer); len(got) != 0 {
		t.Fatalf("viewer still sees: %v", got)
	}
	if rec := ae.call("DELETE", "/api/v1/inboxes/"+staging, "", admin); rec.Code != 404 {
		t.Fatalf("delete again: %d", rec.Code)
	}
}
