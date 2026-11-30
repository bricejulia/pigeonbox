package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// LimitValues is a complete set of limits.
type LimitValues struct {
	MaxMessages     int   `json:"maxMessages" minimum:"1" maximum:"1000000" doc:"Oldest messages are evicted beyond this count"`
	TTLSeconds      int64 `json:"ttlSeconds" minimum:"60" maximum:"31536000" doc:"Messages older than this are deleted"`
	MaxMessageBytes int64 `json:"maxMessageBytes" minimum:"1024" doc:"SMTP rejects larger messages (552)"`
}

// LimitOverride sets some limits of one inbox; absent fields use the defaults.
type LimitOverride struct {
	MaxMessages     *int   `json:"maxMessages,omitempty" minimum:"1" maximum:"1000000"`
	TTLSeconds      *int64 `json:"ttlSeconds,omitempty" minimum:"60" maximum:"31536000"`
	MaxMessageBytes *int64 `json:"maxMessageBytes,omitempty" minimum:"1024"`
}

// GlobalLimits are the instance-wide defaults.
type GlobalLimits struct {
	LimitValues
	ServerMaxMessageBytes int64 `json:"serverMaxMessageBytes" doc:"Hard cap set by --smtp-max-message-bytes"`
}

// InboxLimits are an inbox's overrides and what applies.
type InboxLimits struct {
	Override              LimitOverride `json:"override"`
	Effective             LimitValues   `json:"effective"`
	Defaults              LimitValues   `json:"defaults"`
	ServerMaxMessageBytes int64         `json:"serverMaxMessageBytes"`
}

func toValues(v limits.Values) LimitValues {
	return LimitValues{MaxMessages: v.MaxMessages, TTLSeconds: int64(v.TTL / time.Second), MaxMessageBytes: v.MaxMessageBytes}
}

func fromValues(v LimitValues) limits.Values {
	return limits.Values{MaxMessages: v.MaxMessages, TTL: time.Duration(v.TTLSeconds) * time.Second, MaxMessageBytes: v.MaxMessageBytes}
}

func toOverride(l store.Limits) LimitOverride {
	o := LimitOverride{MaxMessages: l.MaxMessages, MaxMessageBytes: l.MaxMessageBytes}
	if l.TTL != nil {
		s := int64(*l.TTL / time.Second)
		o.TTLSeconds = &s
	}
	return o
}

func fromOverride(o LimitOverride) store.Limits {
	l := store.Limits{MaxMessages: o.MaxMessages, MaxMessageBytes: o.MaxMessageBytes}
	if o.TTLSeconds != nil {
		ttl := time.Duration(*o.TTLSeconds) * time.Second
		l.TTL = &ttl
	}
	return l
}

type globalLimitsOutput struct{ Body GlobalLimits }

type setGlobalLimitsInput struct{ Body LimitValues }

type inboxLimitsOutput struct{ Body InboxLimits }

type setInboxLimitsInput struct {
	InboxID string `path:"inboxId"`
	Body    LimitOverride
}

func (d Deps) globalLimits(ctx context.Context) (*globalLimitsOutput, error) {
	g, err := d.Limits.Global(ctx)
	if err != nil {
		return nil, storeErr(err, "settings")
	}
	return &globalLimitsOutput{Body: GlobalLimits{LimitValues: toValues(g), ServerMaxMessageBytes: d.Limits.Cap}}, nil
}

func (d Deps) inboxLimits(ctx context.Context, in *store.Inbox) (*inboxLimitsOutput, error) {
	g, err := d.Limits.Global(ctx)
	if err != nil {
		return nil, storeErr(err, "settings")
	}
	e, err := d.Limits.Effective(ctx, in)
	if err != nil {
		return nil, storeErr(err, "settings")
	}
	return &inboxLimitsOutput{Body: InboxLimits{
		Override: toOverride(in.Limits), Effective: toValues(e), Defaults: toValues(g), ServerMaxMessageBytes: d.Limits.Cap,
	}}, nil
}

func registerLimits(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-default-limits",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/settings/limits",
		Summary:     "Get the default limits of inboxes",
		Tags:        []string{"Settings"},
	}, func(ctx context.Context, _ *struct{}) (*globalLimitsOutput, error) {
		return d.globalLimits(ctx)
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-default-limits",
		Method:      http.MethodPut,
		Path:        Prefix + "/v1/settings/limits",
		Summary:     "Change the default limits of inboxes",
		Description: "Applies to every inbox without its own override. Admins only.",
		Tags:        []string{"Settings"},
	}, func(ctx context.Context, in *setGlobalLimitsInput) (*globalLimitsOutput, error) {
		if err := d.Limits.SetGlobal(ctx, fromValues(in.Body)); err != nil {
			return nil, storeErr(err, "settings")
		}
		return d.globalLimits(ctx)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-inbox-limits",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/inboxes/{inboxId}/limits",
		Summary:     "Get an inbox's limits",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *inboxPathInput) (*inboxLimitsOutput, error) {
		ib, err := d.Inboxes.Get(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		return d.inboxLimits(ctx, ib)
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-inbox-limits",
		Method:      http.MethodPut,
		Path:        Prefix + "/v1/inboxes/{inboxId}/limits",
		Summary:     "Set an inbox's limit overrides",
		Description: "Replaces all overrides: omitted fields fall back to the defaults.",
		Tags:        []string{"Inboxes"},
	}, func(ctx context.Context, in *setInboxLimitsInput) (*inboxLimitsOutput, error) {
		override := fromOverride(in.Body)
		if err := d.Limits.ValidateOverride(override); err != nil {
			return nil, storeErr(err, "inbox")
		}
		ib, err := d.Inboxes.Get(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		ib.Limits = override
		if err := d.Inboxes.Update(ctx, ib); err != nil {
			return nil, storeErr(err, "inbox")
		}
		return d.inboxLimits(ctx, ib)
	})
}
