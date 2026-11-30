package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (ae *accessEnv) bearer(method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	ae.handler.ServeHTTP(rec, req)
	return rec
}

func (ae *accessEnv) createToken(t *testing.T, c *http.Cookie, body string) CreatedToken {
	t.Helper()
	rec := ae.call("POST", "/api/v1/tokens", body, c)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", rec.Code, rec.Body)
	}
	var tok CreatedToken
	_ = json.Unmarshal(rec.Body.Bytes(), &tok)
	return tok
}

func TestAPITokens(t *testing.T) {
	ae := newAccessEnv(t)
	staging := ae.stagingMsg.InboxID

	tok := ae.createToken(t, ae.manager, `{"name":"CI"}`)
	if !strings.HasPrefix(tok.Secret, "pbx_") || len(tok.Secret) < 40 || tok.Name != "CI" || tok.ReadOnly {
		t.Fatalf("token: %+v", tok)
	}

	// The token acts as its owner, on the API and on SSE.
	if rec := ae.bearer("GET", "/api/v1/inboxes/"+staging+"/messages", "", tok.Secret); rec.Code != 200 {
		t.Fatalf("bearer list: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.bearer("GET", "/api/v1/inboxes/"+ae.other.ID+"/messages", "", tok.Secret); rec.Code != 404 {
		t.Fatalf("bearer beyond owner access: %d", rec.Code)
	}

	// Only the hash is stored; the secret is never listed again.
	rec := ae.call("GET", "/api/v1/tokens", "", ae.manager)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), tok.Secret) || !strings.Contains(rec.Body.String(), `"lastUsedAt"`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var row string
	if err := ae.db.Read.QueryRowContext(t.Context(), `SELECT hex(token_hash) FROM api_tokens WHERE id = ?`, tok.ID).Scan(&row); err != nil || bytes.Contains([]byte(row), []byte(tok.Secret)) {
		t.Fatalf("hash row: %q %v", row, err)
	}

	// Tokens cannot manage tokens.
	if rec := ae.bearer("GET", "/api/v1/tokens", "", tok.Secret); rec.Code != http.StatusForbidden {
		t.Fatalf("token lists tokens: %d", rec.Code)
	}
	if rec := ae.bearer("POST", "/api/v1/tokens", `{"name":"x"}`, tok.Secret); rec.Code != http.StatusForbidden {
		t.Fatalf("token mints token: %d", rec.Code)
	}

	// Garbage and other users' tokens.
	for _, bad := range []string{"pbx_nope", "nope", ""} {
		if rec := ae.bearer("GET", "/api/v1/inboxes", "", bad); rec.Code != http.StatusUnauthorized {
			t.Errorf("bad token %q: %d", bad, rec.Code)
		}
	}
	if rec := ae.call("DELETE", "/api/v1/tokens/"+tok.ID, "", ae.viewer); rec.Code != 404 {
		t.Fatalf("other user revokes: %d", rec.Code)
	}

	// Revoke takes effect immediately.
	if rec := ae.call("DELETE", "/api/v1/tokens/"+tok.ID, "", ae.manager); rec.Code != 204 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := ae.bearer("GET", "/api/v1/inboxes", "", tok.Secret); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked: %d", rec.Code)
	}
}

func TestAPITokenExpiryAndDeactivation(t *testing.T) {
	ae := newAccessEnv(t)
	tok := ae.createToken(t, ae.viewer, `{"name":"short","expiresInDays":1}`)
	if tok.ExpiresAt == nil || time.Until(*tok.ExpiresAt) < 23*time.Hour {
		t.Fatalf("expiry: %+v", tok.ExpiresAt)
	}
	// Expire it.
	if _, err := ae.db.Write.ExecContext(t.Context(), `UPDATE api_tokens SET expires_at = 1 WHERE id = ?`, tok.ID); err != nil {
		t.Fatal(err)
	}
	if rec := ae.bearer("GET", "/api/v1/inboxes", "", tok.Secret); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired: %d", rec.Code)
	}

	// Deactivating the owner revokes their tokens.
	tok = ae.createToken(t, ae.viewer, `{"name":"long"}`)
	admin := adminCookie(t, ae)
	v, _ := ae.deps.Users.GetByEmail(t.Context(), "v@x.test")
	if rec := ae.call("PATCH", "/api/v1/users/"+v.ID, `{"active":false}`, admin); rec.Code != 200 {
		t.Fatalf("deactivate: %d", rec.Code)
	}
	if rec := ae.bearer("GET", "/api/v1/inboxes", "", tok.Secret); rec.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated owner: %d", rec.Code)
	}
	if ts, _ := ae.deps.Tokens.Store.ListForUser(t.Context(), v.ID); len(ts) != 0 {
		t.Fatalf("tokens survive deactivation: %d", len(ts))
	}
}

func TestAPITokensDevMode(t *testing.T) {
	e := newEnv(t)
	ae := &accessEnv{env: e}
	if rec := ae.call("POST", "/api/v1/tokens", `{"name":"x"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("dev create: %d %s", rec.Code, rec.Body)
	}
	if rec := ae.call("GET", "/api/v1/tokens", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tokens":[]`) {
		t.Fatalf("dev list: %d %s", rec.Code, rec.Body)
	}
}
