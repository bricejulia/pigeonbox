package api

import (
	"context"
	"net/http"
	"regexp"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/mail"
)

// cspHTML is the Content-Security-Policy of rendered HTML bodies. The CSP
// sandbox directive (no allow-scripts, no allow-same-origin) applies even
// when the URL is opened directly instead of inside the UI's iframe.
const (
	cspHTML = "default-src 'none'; style-src 'unsafe-inline'; font-src data:; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'self'; " +
		"sandbox allow-popups allow-popups-to-escape-sandbox; img-src data:"
	cspRemoteImages = " http: https:"
	// cspText forbids everything: text bodies never load anything.
	cspText = "default-src 'none'; sandbox"
)

// linkTarget makes links open in a new tab instead of inside the iframe.
const linkTarget = `<base target="_blank">`

var (
	headTag    = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)
	doctypeTag = regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)
)

// withLinkTarget inserts linkTarget inside <head>, or after the doctype, so
// the document keeps its rendering mode.
func withLinkTarget(html string) string {
	for _, re := range []*regexp.Regexp{headTag, doctypeTag} {
		if loc := re.FindStringIndex(html); loc != nil {
			return html[:loc[1]] + linkTarget + html[loc[1]:]
		}
	}
	return linkTarget + html
}

type bodyOutput struct {
	ContentType    string `header:"Content-Type"`
	CSP            string `header:"Content-Security-Policy"`
	NoSniff        string `header:"X-Content-Type-Options"`
	ReferrerPolicy string `header:"Referrer-Policy"`
	CacheControl   string `header:"Cache-Control"`
	Body           []byte
}

func newBody(contentType, csp string, body []byte) *bodyOutput {
	return &bodyOutput{
		ContentType:    contentType,
		CSP:            csp,
		NoSniff:        "nosniff",
		ReferrerPolicy: "no-referrer",
		CacheControl:   "private, no-cache",
		Body:           body,
	}
}

type htmlInput struct {
	ID     string `path:"id"`
	Images bool   `query:"images" doc:"Allow remote images (blocked by default to avoid tracking pixels)"`
}

func textResponse(contentType, desc string) map[string]*huma.Response {
	return map[string]*huma.Response{"200": {
		Description: desc,
		Content:     map[string]*huma.MediaType{contentType: {Schema: &huma.Schema{Type: "string"}}},
	}}
}

func registerMessageBodies(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-message-text",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/messages/{id}/text",
		Summary:     "Get the plain-text body",
		Description: "Falls back to a text conversion of the HTML body when the message has no text part.",
		Tags:        []string{"Messages"},
		Responses:   textResponse("text/plain", "Plain-text body"),
	}, func(ctx context.Context, in *messageInput) (*bodyOutput, error) {
		_, raw, err := loadMessage(ctx, d, in.ID)
		if err != nil {
			return nil, err
		}
		p := mail.Parse(raw)
		if p.Text == "" {
			return nil, huma.Error404NotFound("message has no text body")
		}
		return newBody("text/plain; charset=utf-8", cspText, []byte(p.Text)), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-message-html",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/messages/{id}/html",
		Summary:     "Get the HTML body for a sandboxed iframe",
		Description: "Inline cid: images are embedded as data: URIs. A strict CSP blocks scripts, " +
			"forms and every network request except remote images when images=true.",
		Tags:      []string{"Messages"},
		Responses: textResponse("text/html", "HTML body"),
	}, func(ctx context.Context, in *htmlInput) (*bodyOutput, error) {
		_, raw, err := loadMessage(ctx, d, in.ID)
		if err != nil {
			return nil, err
		}
		html, ok := mail.HTMLWithInlineParts(raw)
		if !ok {
			return nil, huma.Error404NotFound("message has no HTML body")
		}
		csp := cspHTML
		if in.Images {
			csp += cspRemoteImages
		}
		return newBody("text/html; charset=utf-8", csp, []byte(withLinkTarget(html))), nil
	})
}
