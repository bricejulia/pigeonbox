package api

import (
	"bytes"
	"mime"
	"net/http"
	"strconv"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/mail"
)

func TestDownloadRaw(t *testing.T) {
	e := newEnv(t)
	raw := readFixture(t, "tickets.eml")
	m := e.deliver(raw)

	rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/raw")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), raw) {
		t.Fatalf("raw: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	h := rec.Header()
	if h.Get("Content-Type") != "message/rfc822" || h.Get("Content-Length") != strconv.Itoa(len(raw)) {
		t.Fatalf("headers: %v", h)
	}
	if _, params, err := mime.ParseMediaType(h.Get("Content-Disposition")); err != nil || params["filename"] != m.ID+".eml" {
		t.Fatalf("disposition: %q", h.Get("Content-Disposition"))
	}
	if rec := e.do(http.MethodGet, "/api/v1/messages/nope/raw"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
}

func TestDownloadAttachment(t *testing.T) {
	e := newEnv(t)
	raw := readFixture(t, "tickets.eml")
	m := e.deliver(raw)
	stored, err := e.deps.Messages.Get(t.Context(), m.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, at := range stored.Attachments {
		_, want, err := mail.PartContent(raw, at.PartIndex)
		if err != nil {
			t.Fatal(err)
		}
		rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/attachments/"+at.ID)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Fatalf("%s: %d", at.Filename, rec.Code)
		}
		h := rec.Header()
		if h.Get("Content-Type") != at.ContentType || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") == "" {
			t.Fatalf("%s headers: %v", at.Filename, h)
		}
		disp, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
		if err != nil || disp != "attachment" || params["filename"] != at.Filename {
			t.Fatalf("%s disposition: %q", at.Filename, h.Get("Content-Disposition"))
		}
	}

	if rec := e.do(http.MethodGet, "/api/v1/messages/"+m.ID+"/attachments/nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown attachment: %d", rec.Code)
	}
}

func TestDisposition(t *testing.T) {
	for name, want := range map[string]string{
		"":                  "attachment",
		"report.pdf":        "attachment; filename=report.pdf",
		"billet à Lyon.pdf": "attachment; filename*=utf-8''billet%20%C3%A0%20Lyon.pdf",
		`a"b.txt`:           `attachment; filename="a\"b.txt"`,
	} {
		if got := disposition(name); got != want {
			t.Errorf("%q → %q, want %q", name, got, want)
		}
	}
}
