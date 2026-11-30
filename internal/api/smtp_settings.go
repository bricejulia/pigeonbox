package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/inbox"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// SMTPInfo describes how apps reach the SMTP server.
type SMTPInfo struct {
	Host       string
	Port       int
	StartTLS   bool
	RequireTLS bool
	// DefaultInboxID receives mail sent without AUTH ("" when AUTH is required).
	DefaultInboxID string
}

// SMTPSettings is what an app needs to send mail into an inbox.
type SMTPSettings struct {
	Host     string `json:"host" example:"mail.example.com"`
	Port     int    `json:"port" example:"1025"`
	Username string `json:"username"`
	Password string `json:"password"`
	StartTLS bool   `json:"startTls" doc:"STARTTLS offered"`
	// RequireTLS: AUTH is refused before STARTTLS.
	RequireTLS bool `json:"requireTls" doc:"AUTH refused before STARTTLS"`
	// AcceptsUnauthenticated: this is the default inbox for mail without AUTH.
	AcceptsUnauthenticated bool `json:"acceptsUnauthenticated" doc:"Also receives mail sent without SMTP AUTH (default inbox)"`
}

type smtpSettingsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         SMTPSettings
}

func (d Deps) smtpSettings(in *store.Inbox, creds inbox.Credentials) *smtpSettingsOutput {
	return &smtpSettingsOutput{CacheControl: "no-store", Body: SMTPSettings{
		Host: d.SMTP.Host, Port: d.SMTP.Port, Username: creds.Username, Password: creds.Password,
		StartTLS: d.SMTP.StartTLS, RequireTLS: d.SMTP.RequireTLS,
		AcceptsUnauthenticated: d.SMTP.DefaultInboxID == in.ID,
	}}
}

func registerSMTPSettings(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-inbox-smtp",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/inboxes/{inboxId}/smtp",
		Summary:     "Get the inbox's SMTP settings and credentials",
		Description: "Managers only. The password is decrypted on demand and never logged.",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *inboxPathInput) (*smtpSettingsOutput, error) {
		ib, err := d.Inboxes.Get(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		pw, err := d.InboxService.Password(ib)
		if err != nil {
			return nil, huma.Error500InternalServerError("cannot decrypt the SMTP password (was the secret key changed?)", err)
		}
		return d.smtpSettings(ib, inbox.Credentials{Username: ib.SMTPUsername, Password: pw}), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "rotate-inbox-smtp",
		Method:      http.MethodPost,
		Path:        Prefix + "/v1/inboxes/{inboxId}/smtp/rotate",
		Summary:     "Generate a new SMTP password",
		Description: "The old password stops working immediately; the username is kept.",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *inboxPathInput) (*smtpSettingsOutput, error) {
		ib, creds, err := d.InboxService.Rotate(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		d.logger().InfoContext(ctx, "smtp password rotated", "inbox", ib.ID, "by", grantor(ctx))
		return d.smtpSettings(ib, creds), nil
	})
}
