// Package mail parses raw RFC 5322 messages into the fields pigeonbox stores
// and displays. Parsing is lenient: a malformed message still yields whatever
// could be read, because the raw source is always kept.
package mail

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/jhillyerd/enmime/v2"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// Part describes one non-body MIME part (attachment, inline image, ...).
type Part struct {
	// Index is stable for a given raw message; use it with PartContent.
	Index       int
	Filename    string
	ContentType string
	ContentID   string
	Inline      bool
	Size        int64
}

// Parsed is the result of Parse.
type Parsed struct {
	MessageID string
	Subject   string
	From      []store.Address
	To        []store.Address
	Cc        []store.Address
	Bcc       []store.Address
	Date      *time.Time
	Text      string
	HTML      string
	Parts     []Part
	// Warnings lists recoverable parse problems.
	Warnings []string
}

// HasAttachments reports whether any part is a non-inline attachment.
func (p *Parsed) HasAttachments() bool {
	for _, part := range p.Parts {
		if !part.Inline {
			return true
		}
	}
	return false
}

// Parse extracts headers, bodies and part metadata from raw. It never fails:
// unreadable input yields empty fields plus Warnings, since the raw source is
// stored regardless.
func Parse(raw []byte) *Parsed {
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		return parseHeadersOnly(raw, err)
	}

	p := &Parsed{
		MessageID: strings.TrimSpace(env.GetHeader("Message-ID")),
		Subject:   env.GetHeader("Subject"),
		Text:      env.Text,
		HTML:      env.HTML,
	}
	p.From, p.Warnings = addressList(env, "From", p.Warnings)
	p.To, p.Warnings = addressList(env, "To", p.Warnings)
	p.Cc, p.Warnings = addressList(env, "Cc", p.Warnings)
	p.Bcc, p.Warnings = addressList(env, "Bcc", p.Warnings)
	if d, err := env.Date(); err == nil {
		d = d.UTC()
		p.Date = &d
	}
	for i, part := range parts(env) {
		p.Parts = append(p.Parts, Part{
			Index:       i,
			Filename:    part.FileName,
			ContentType: part.ContentType,
			ContentID:   strings.Trim(part.ContentID, "<>"),
			Inline:      part.Disposition != "attachment",
			Size:        int64(len(part.Content)),
		})
	}
	for _, e := range env.Errors {
		p.Warnings = append(p.Warnings, e.Error())
	}
	return p
}

// PartContent returns the decoded content of the part with the given Index.
func PartContent(raw []byte, index int) (Part, []byte, error) {
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		return Part{}, nil, err
	}
	all := parts(env)
	if index < 0 || index >= len(all) {
		return Part{}, nil, fmt.Errorf("part %d: %w", index, store.ErrNotFound)
	}
	part := all[index]
	return Part{
		Index:       index,
		Filename:    part.FileName,
		ContentType: part.ContentType,
		ContentID:   strings.Trim(part.ContentID, "<>"),
		Inline:      part.Disposition != "attachment",
		Size:        int64(len(part.Content)),
	}, part.Content, nil
}

// parts returns non-body parts in a deterministic order: inlines,
// attachments, then other parts.
func parts(env *enmime.Envelope) []*enmime.Part {
	all := make([]*enmime.Part, 0, len(env.Inlines)+len(env.Attachments)+len(env.OtherParts))
	all = append(all, env.Inlines...)
	all = append(all, env.Attachments...)
	return append(all, env.OtherParts...)
}

func addressList(env *enmime.Envelope, header string, warnings []string) ([]store.Address, []string) {
	if env.GetHeader(header) == "" {
		return nil, warnings
	}
	list, err := env.AddressList(header)
	if err != nil && !errors.Is(err, netmail.ErrHeaderNotPresent) {
		warnings = append(warnings, fmt.Sprintf("%s: %v", header, err))
	}
	return convert(list), warnings
}

func convert(list []*netmail.Address) []store.Address {
	if len(list) == 0 {
		return nil
	}
	out := make([]store.Address, 0, len(list))
	for _, a := range list {
		out = append(out, store.Address{Name: a.Name, Address: a.Address})
	}
	return out
}

// parseHeadersOnly is the fallback when MIME parsing fails entirely.
func parseHeadersOnly(raw []byte, cause error) *Parsed {
	msg, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return &Parsed{Warnings: []string{"unparseable message: " + errors.Join(cause, err).Error()}}
	}
	h := msg.Header
	subject := h.Get("Subject")
	if decoded, err := new(mime.WordDecoder).DecodeHeader(subject); err == nil {
		subject = decoded
	}
	p := &Parsed{
		MessageID: strings.TrimSpace(h.Get("Message-ID")),
		Subject:   subject,
		Warnings:  []string{"MIME parse failed, headers only: " + cause.Error()},
	}
	for _, f := range []struct {
		name string
		dst  *[]store.Address
	}{{"From", &p.From}, {"To", &p.To}, {"Cc", &p.Cc}, {"Bcc", &p.Bcc}} {
		if list, err := h.AddressList(f.name); err == nil {
			*f.dst = convert(list)
		}
	}
	if d, err := h.Date(); err == nil {
		d = d.UTC()
		p.Date = &d
	}
	return p
}
