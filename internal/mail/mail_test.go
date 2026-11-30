package mail

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParsePlain(t *testing.T) {
	p := Parse(fixture(t, "plain.eml"))
	if p.Subject != "Plain hello" || p.MessageID != "<plain@app.test>" {
		t.Fatalf("headers: %+v", p)
	}
	if len(p.From) != 1 || p.From[0] != (store.Address{Name: "App", Address: "noreply@app.test"}) {
		t.Fatalf("from: %+v", p.From)
	}
	want := time.Date(2026, 11, 29, 9, 42, 7, 0, time.UTC)
	if p.Date == nil || !p.Date.Equal(want) {
		t.Fatalf("date: %v", p.Date)
	}
	if p.Text == "" || p.HTML != "" || len(p.Parts) != 0 || p.HasAttachments() {
		t.Fatalf("body/parts: %+v", p)
	}
}

func TestParseMultipartWithAttachments(t *testing.T) {
	raw := fixture(t, "tickets.eml")
	p := Parse(raw)
	if p.Subject != "Vos billets pour Jazz à Vienne 🎷" {
		t.Fatalf("encoded-word subject: %q", p.Subject)
	}
	if len(p.To) != 2 || p.To[0].Name != "Bob" || p.To[1].Address != "alice@example.com" || len(p.Cc) != 1 {
		t.Fatalf("recipients: to=%+v cc=%+v", p.To, p.Cc)
	}
	if p.Text == "" || p.HTML == "" {
		t.Fatal("expected text and html bodies")
	}
	if len(p.Parts) != 2 {
		t.Fatalf("parts: %+v", p.Parts)
	}
	logo, pdf := p.Parts[0], p.Parts[1]
	if !logo.Inline || logo.ContentID != "logo@app.test" || logo.ContentType != "image/png" || logo.Index != 0 {
		t.Fatalf("inline part: %+v", logo)
	}
	if pdf.Inline || pdf.Filename != "tickets.pdf" || pdf.ContentType != "application/pdf" || pdf.Size == 0 || pdf.Index != 1 {
		t.Fatalf("attachment part: %+v", pdf)
	}
	if !p.HasAttachments() {
		t.Fatal("HasAttachments should be true")
	}

	part, content, err := PartContent(raw, pdf.Index)
	if err != nil {
		t.Fatal(err)
	}
	if part.Filename != "tickets.pdf" || string(content[:5]) != "%PDF-" {
		t.Fatalf("part content: %+v %q", part, content)
	}
	if _, _, err := PartContent(raw, 9); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing part: %v", err)
	}
}

func TestParseInlineOnlyIsNotAttachment(t *testing.T) {
	p := &Parsed{Parts: []Part{{Inline: true}}}
	if p.HasAttachments() {
		t.Fatal("inline images must not count as attachments")
	}
}

func TestParseHTMLWithoutDate(t *testing.T) {
	p := Parse(fixture(t, "html-no-date.eml"))
	if p.Date != nil || p.HTML == "" {
		t.Fatalf("got %+v", p)
	}
}

func TestParseMalformedIsLenient(t *testing.T) {
	p := Parse(fixture(t, "malformed.eml"))
	if p.Subject != "Broken multipart" || len(p.From) != 1 {
		t.Fatalf("headers should survive: %+v", p)
	}
	if len(p.Warnings) == 0 {
		t.Fatal("expected warnings")
	}
}

func TestParseGarbage(t *testing.T) {
	p := Parse([]byte("this is not an email at all"))
	if p.Subject != "" || len(p.Warnings) == 0 {
		t.Fatalf("garbage should give empty fields + warning: %+v", p)
	}
}

func TestHeadersOrderAndDecoding(t *testing.T) {
	raw := []byte("X-B: second\r\nSubject: =?ISO-8859-1?Q?caf=E9?=\r\nX-Folded: one\r\n\ttwo\r\nbogus line\r\nX-B: again\r\n\r\nBody: not a header\r\n")
	got := Headers(raw)
	want := []Header{{"X-B", "second"}, {"Subject", "café"}, {"X-Folded", "one two"}, {"X-B", "again"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("header %d: %+v want %+v", i, got[i], want[i])
		}
	}

	h := Headers(fixture(t, "tickets.eml"))
	if h[0].Name != "From" || h[3].Value != "Vos billets pour Jazz à Vienne 🎷" {
		t.Fatalf("tickets headers: %+v", h[:4])
	}
}

func TestHTMLWithInlineParts(t *testing.T) {
	html, ok := HTMLWithInlineParts(fixture(t, "tickets.eml"))
	if !ok {
		t.Fatal("tickets has HTML")
	}
	if strings.Contains(html, "cid:") || !strings.Contains(html, `src="data:image/png;base64,`) {
		t.Fatalf("cid not resolved: %s", html)
	}
	if _, ok := HTMLWithInlineParts(fixture(t, "plain.eml")); ok {
		t.Fatal("plain has no HTML")
	}
}
