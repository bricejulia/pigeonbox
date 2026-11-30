package mail

import (
	"bytes"
	"mime"
	"strings"

	"golang.org/x/net/html/charset"
)

// Header is one top-level header field.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charset.NewReaderLabel}

// Headers returns the top-level header fields of raw in their original order,
// unfolded, with RFC 2047 encoded words decoded. Lines that are not valid
// fields are skipped.
func Headers(raw []byte) []Header {
	end := len(raw)
	for _, sep := range [][]byte{[]byte("\r\n\r\n"), []byte("\n\n")} {
		if i := bytes.Index(raw, sep); i >= 0 && i < end {
			end = i
		}
	}
	var out []Header
	for line := range strings.Lines(string(raw[:end])) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(out) > 0 {
			out[len(out)-1].Value += " " + strings.TrimSpace(line)
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		out = append(out, Header{Name: name, Value: strings.TrimSpace(value)})
	}
	for i := range out {
		if dec, err := wordDecoder.DecodeHeader(out[i].Value); err == nil {
			out[i].Value = dec
		}
	}
	return out
}
