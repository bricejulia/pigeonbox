package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSMTPSettings(t *testing.T) {
	ae := newAccessEnv(t)
	ae.deps.SMTP = SMTPInfo{Host: "mail.example.test", Port: 2525, StartTLS: true}
	ae.handler = http.NewServeMux()
	New(ae.handler.(*http.ServeMux), ae.deps)

	// A real inbox with generated credentials.
	admin := adminCookie(t, ae)
	rec := ae.call("POST", "/api/v1/inboxes", `{"name":"Creds"}`, admin)
	var in InboxDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &in)

	rec = ae.call("GET", "/api/v1/inboxes/"+in.ID+"/smtp", "", admin)
	var s SMTPSettings
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	if rec.Code != 200 || s.Host != "mail.example.test" || s.Port != 2525 || !s.StartTLS || len(s.Username) != 12 || len(s.Password) != 24 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cacheable credentials: %v", rec.Header())
	}

	rec = ae.call("POST", "/api/v1/inboxes/"+in.ID+"/smtp/rotate", "", admin)
	var r SMTPSettings
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || r.Username != s.Username || r.Password == s.Password {
		t.Fatalf("rotate: %d %s", rec.Code, rec.Body)
	}

	staging := ae.stagingMsg.InboxID
	if rec := ae.call("GET", "/api/v1/inboxes/"+staging+"/smtp", "", ae.viewer); rec.Code != 403 {
		t.Fatalf("viewer reads credentials: %d", rec.Code)
	}
	if rec := ae.call("POST", "/api/v1/inboxes/"+staging+"/smtp/rotate", "", ae.ou); rec.Code != 404 {
		t.Fatalf("outsider rotates: %d", rec.Code)
	}
}
