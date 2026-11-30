package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLimitsAPI(t *testing.T) {
	ae := newAccessEnv(t)
	admin := adminCookie(t, ae)
	staging := ae.stagingMsg.InboxID

	rec := ae.call("GET", "/api/v1/settings/limits", "", admin)
	var g GlobalLimits
	_ = json.Unmarshal(rec.Body.Bytes(), &g)
	if rec.Code != 200 || g.MaxMessages != 1000 || g.TTLSeconds != 7*24*3600 || g.MaxMessageBytes != 25<<20 || g.ServerMaxMessageBytes != 25<<20 {
		t.Fatalf("defaults: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("GET", "/api/v1/settings/limits", "", ae.manager); rec.Code != 403 {
		t.Fatalf("member reads defaults: %d", rec.Code)
	}
	for _, bad := range []string{
		`{"maxMessages":0,"ttlSeconds":3600,"maxMessageBytes":2048}`,
		`{"maxMessages":10,"ttlSeconds":10,"maxMessageBytes":2048}`,
		`{"maxMessages":10,"ttlSeconds":3600,"maxMessageBytes":52428800}`,
	} {
		if rec := ae.call("PUT", "/api/v1/settings/limits", bad, admin); rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s accepted: %d", bad, rec.Code)
		}
	}
	if rec := ae.call("PUT", "/api/v1/settings/limits", `{"maxMessages":200,"ttlSeconds":86400,"maxMessageBytes":1048576}`, admin); rec.Code != 200 {
		t.Fatalf("set defaults: %d %s", rec.Code, rec.Body)
	}

	// Manager overrides one limit; the others follow the defaults.
	rec = ae.call("PUT", "/api/v1/inboxes/"+staging+"/limits", `{"maxMessages":50}`, ae.manager)
	var l InboxLimits
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	if rec.Code != 200 || l.Effective.MaxMessages != 50 || l.Effective.TTLSeconds != 86400 || l.Effective.MaxMessageBytes != 1<<20 ||
		l.Override.MaxMessages == nil || l.Override.TTLSeconds != nil || l.Defaults.MaxMessages != 200 {
		t.Fatalf("override: %d %s", rec.Code, rec.Body)
	}
	// PUT replaces: an empty body clears the override.
	rec = ae.call("PUT", "/api/v1/inboxes/"+staging+"/limits", `{}`, ae.manager)
	l = InboxLimits{}
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	if l.Effective.MaxMessages != 200 || l.Override.MaxMessages != nil {
		t.Fatalf("clear: %s", rec.Body)
	}
	if rec := ae.call("PUT", "/api/v1/inboxes/"+staging+"/limits", `{"maxMessageBytes":99999999}`, ae.manager); rec.Code != 400 {
		t.Fatalf("over server cap: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("GET", "/api/v1/inboxes/"+staging+"/limits", "", ae.viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer reads limits: %d", rec.Code)
	}
}
