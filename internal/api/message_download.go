package api

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/mail"
)

// cspDownload stops a downloaded file from running anything should a browser
// render it anyway.
const cspDownload = "default-src 'none'; sandbox"

func setDownloadHeaders(ctx huma.Context, contentType, filename string, size int64) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	ctx.SetHeader("Content-Type", contentType)
	ctx.SetHeader("Content-Disposition", disposition(filename))
	ctx.SetHeader("Content-Length", strconv.FormatInt(size, 10))
	ctx.SetHeader("Content-Security-Policy", cspDownload)
	ctx.SetHeader("X-Content-Type-Options", "nosniff")
	ctx.SetHeader("Cache-Control", "private, no-cache")
}

// disposition always forces a download: attachments are untrusted content
// served from the app origin.
func disposition(filename string) string {
	if filename == "" {
		return "attachment"
	}
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); v != "" {
		return v
	}
	return "attachment"
}

func binaryResponse(contentType, desc string) map[string]*huma.Response {
	return map[string]*huma.Response{"200": {
		Description: desc,
		Content:     map[string]*huma.MediaType{contentType: {Schema: &huma.Schema{Type: "string", Format: "binary"}}},
	}}
}

type attachmentInput struct {
	ID           string `path:"id"`
	AttachmentID string `path:"attachmentId"`
}

func registerMessageDownloads(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-message-raw",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/messages/{id}/raw",
		Summary:     "Download the raw .eml source",
		Tags:        []string{"Messages"},
		Responses:   binaryResponse("message/rfc822", "Raw RFC 5322 source"),
	}, func(ctx context.Context, in *messageInput) (*huma.StreamResponse, error) {
		m, err := d.Messages.Get(ctx, in.ID)
		if err != nil {
			return nil, storeErr(err, "message")
		}
		r, err := d.Blobs.Get(ctx, m.BlobKey)
		if err != nil {
			return nil, storeErr(err, "message source")
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer func() { _ = r.Close() }()
			setDownloadHeaders(hctx, "message/rfc822", m.ID+".eml", m.Size)
			hctx.SetStatus(http.StatusOK)
			// Headers are sent; a copy error can only abort the connection.
			_, _ = io.Copy(hctx.BodyWriter(), r)
		}}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-message-attachment",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/messages/{id}/attachments/{attachmentId}",
		Summary:     "Download an attachment or inline part",
		Description: "Always served with Content-Disposition: attachment.",
		Tags:        []string{"Messages"},
		Responses:   binaryResponse("application/octet-stream", "Decoded part content, with its own Content-Type"),
	}, func(ctx context.Context, in *attachmentInput) (*huma.StreamResponse, error) {
		m, raw, err := loadMessage(ctx, d, in.ID)
		if err != nil {
			return nil, err
		}
		idx := -1
		for _, at := range m.Attachments {
			if at.ID == in.AttachmentID {
				idx = at.PartIndex
			}
		}
		if idx < 0 {
			return nil, huma.Error404NotFound("attachment not found")
		}
		part, content, err := mail.PartContent(raw, idx)
		if err != nil {
			return nil, storeErr(err, "attachment")
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			setDownloadHeaders(hctx, part.ContentType, part.Filename, int64(len(content)))
			hctx.SetStatus(http.StatusOK)
			_, _ = hctx.BodyWriter().Write(content)
		}}, nil
	})
}
