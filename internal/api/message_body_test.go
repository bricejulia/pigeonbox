package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestMessageHTML(t *testing.T) {
	e := newEnv(t)
	m := e.deliver([]byte("From: a@app.test\r\nTo: b@example.com\r\nSubject: html\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n\r\n" +
		"<!DOCTYPE html><html><head><title>x</title></head><body>" +
		"<script>alert(1)</script><img src=\"https://tracker.test/p.gif\"><a href=\"https://example.com\">go</a></body></html>\r\n"))
	path := "/api/v1/messages/" + m.ID + "/html"

	rec := e.do(http.MethodGet, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("html: %d %s", rec.Code, rec.Body)
	}
	h := rec.Header()
	csp := h.Get("Content-Security-Policy")
	if !strings.HasPrefix(h.Get("Content-Type"), "text/html") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers: %v", h)
	}
	for _, want := range []string{"default-src 'none'", "sandbox ", "img-src data:", "form-action 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q lacks %q", csp, want)
		}
	}
	// Scripts: no script-src (falls back to default-src 'none') and no allow-scripts in sandbox.
	if strings.Contains(csp, "script-src") || strings.Contains(csp, "allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("CSP allows scripts or same origin: %q", csp)
	}
	if strings.Contains(csp, "https:") {
		t.Fatalf("remote images allowed by default: %q", csp)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "<!DOCTYPE html><html><head><base target=\"_blank\"><title>") {
		t.Fatalf("base target not inside head: %s", body[:80])
	}

	rec = e.do(http.MethodGet, path+"?images=1")
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.HasSuffix(csp, "img-src data: http: https:") {
		t.Fatalf("images=1 CSP: %q", csp)
	}

	if rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/text"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go") {
		t.Fatalf("text fallback from HTML: %d %q", rec.Code, rec.Body)
	}
}

func TestMessageHTMLInlineCID(t *testing.T) {
	e := newEnv(t)
	m := e.deliver(readFixture(t, "tickets.eml"))
	rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/html")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "cid:") || !strings.Contains(rec.Body.String(), "data:image/png;base64,") {
		t.Fatalf("cid: %d %s", rec.Code, rec.Body)
	}
}

func TestMessageTextOnly(t *testing.T) {
	e := newEnv(t)
	m := e.deliver(readFixture(t, "plain.eml"))
	rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/text")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Body.Len() == 0 {
		t.Fatalf("text: %d %v", rec.Code, rec.Header())
	}
	if rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/html"); rec.Code != http.StatusNotFound {
		t.Fatalf("no html: %d", rec.Code)
	}
}

func TestWithLinkTarget(t *testing.T) {
	for in, want := range map[string]string{
		"<p>x</p>":                       `<base target="_blank"><p>x</p>`,
		"<!doctype html><p>x</p>":        `<!doctype html><base target="_blank"><p>x</p>`,
		`<html><HEAD lang="en"><p>x</p>`: `<html><HEAD lang="en"><base target="_blank"><p>x</p>`,
		"<header>x</header>":             `<base target="_blank"><header>x</header>`,
	} {
		if got := withLinkTarget(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
