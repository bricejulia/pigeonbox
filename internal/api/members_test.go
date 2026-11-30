package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func (ae *accessEnv) call(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	ae.handler.ServeHTTP(rec, req)
	return rec
}

func TestMembers(t *testing.T) {
	ae := newAccessEnv(t)
	base := "/api/v1/inboxes/" + ae.stagingMsg.InboxID + "/members"

	if rec := ae.call("GET", base, "", ae.viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer lists members: %d", rec.Code)
	}
	rec := ae.call("GET", base, "", ae.manager)
	var list MemberList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Members) != 2 {
		t.Fatalf("members: %d %s", rec.Code, rec.Body)
	}
	managerID := ""
	for _, m := range list.Members {
		if m.Role == "manager" {
			managerID = m.UserID
		}
	}

	// Manager grants the outsider viewer access by email.
	rec = ae.call("POST", base, `{"email":"O@x.test","role":"viewer"}`, ae.manager)
	var added InboxMember
	_ = json.Unmarshal(rec.Body.Bytes(), &added)
	if rec.Code != 200 || added.Email != "o@x.test" || added.Role != "viewer" || added.GrantedBy != managerID {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if got := ae.inboxNames(ae.ou); got["Staging"] != "viewer" {
		t.Fatalf("outsider now sees: %v", got)
	}
	if rec := ae.call("POST", base, `{"email":"nobody@x.test","role":"viewer"}`, ae.manager); rec.Code != 404 || !strings.Contains(rec.Body.String(), "invite") {
		t.Fatalf("uninvited email: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("POST", base, `{"email":"o@x.test","role":"owner"}`, ae.manager); rec.Code != 422 {
		t.Fatalf("bad role: %d", rec.Code)
	}

	// Promote, then the last-manager rule.
	if rec := ae.call("PUT", base+"/"+added.UserID, `{"role":"manager"}`, ae.manager); rec.Code != 200 {
		t.Fatalf("promote: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("DELETE", base+"/"+managerID, "", ae.manager); rec.Code != 204 {
		t.Fatalf("remove one of two managers: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("DELETE", base+"/"+added.UserID, "", ae.ou); rec.Code != 409 {
		t.Fatalf("last manager removes self: %d", rec.Code)
	}
	if rec := ae.call("PUT", base+"/"+added.UserID, `{"role":"viewer"}`, ae.ou); rec.Code != 409 {
		t.Fatalf("last manager demotes self: %d", rec.Code)
	}
	// The removed manager lost access: 404, not 403.
	if rec := ae.call("GET", base, "", ae.manager); rec.Code != 404 {
		t.Fatalf("former manager: %d", rec.Code)
	}
	if rec := ae.call("DELETE", base+"/nope", "", ae.ou); rec.Code != 404 {
		t.Fatalf("unknown member: %d", rec.Code)
	}
	// Other inbox stays invisible to its non-members.
	if rec := ae.call("GET", "/api/v1/inboxes/"+ae.other.ID+"/members", "", ae.ou); rec.Code != 404 {
		t.Fatalf("other inbox members: %d", rec.Code)
	}
}

func TestMembersAdminBypassesLastManager(t *testing.T) {
	e := newEnv(t) // dev mode: admin, no stored user
	ae := &accessEnv{env: e}
	base := "/api/v1/inboxes/" + e.inbox.ID + "/members"
	u := &store.User{Email: "solo@x.test", Active: true}
	if err := e.deps.Users.Create(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	rec := ae.call("POST", base, `{"email":"solo@x.test","role":"manager"}`, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "grantedBy") {
		t.Fatalf("add as dev admin (no grantedBy): %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("DELETE", base+"/"+u.ID, "", nil); rec.Code != 204 {
		t.Fatalf("admin removes last manager: %d %s", rec.Code, rec.Body)
	}
}
