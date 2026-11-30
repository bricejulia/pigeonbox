package mail

import (
	"bytes"
	"encoding/base64"
	"mime"
	"net/url"
	"regexp"
	"strings"

	"github.com/jhillyerd/enmime/v2"
)

// cidRef matches a cid: URL inside an attribute value or CSS url().
var cidRef = regexp.MustCompile(`(?i)cid:([^"'\s()<>]+)`)

// HTMLWithInlineParts returns the HTML body of raw with every cid: reference
// to an inline part replaced by a data: URI, so it renders without any
// network request. ok is false when the message has no HTML body.
func HTMLWithInlineParts(raw []byte) (html string, ok bool) {
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil || env.HTML == "" {
		return "", false
	}
	byCID := map[string]*enmime.Part{}
	for _, p := range parts(env) {
		if id := strings.Trim(p.ContentID, "<>"); id != "" {
			byCID[strings.ToLower(id)] = p
		}
	}
	if len(byCID) == 0 {
		return env.HTML, true
	}
	return cidRef.ReplaceAllStringFunc(env.HTML, func(ref string) string {
		id := ref[len("cid:"):]
		if dec, err := url.PathUnescape(id); err == nil {
			id = dec
		}
		p, found := byCID[strings.ToLower(id)]
		if !found {
			return ref
		}
		ct, _, err := mime.ParseMediaType(p.ContentType)
		if err != nil || strings.ContainsAny(ct, `"';,`) {
			ct = "application/octet-stream"
		}
		return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(p.Content)
	}), true
}
