package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Token describes a personal API token (never its secret).
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	ReadOnly   bool       `json:"readOnly"`
	InboxIDs   []string   `json:"inboxIds" doc:"Empty: every inbox the owner can access"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
}

// CreatedToken includes the secret, returned only once.
type CreatedToken struct {
	Token
	Secret string `json:"token" doc:"Send as Authorization: Bearer <token>. Shown only once."`
}

// TokenList lists the caller's tokens, newest first.
type TokenList struct {
	Tokens []Token `json:"tokens"`
}

type createTokenInput struct {
	Body struct {
		Name          string   `json:"name" minLength:"1" maxLength:"100"`
		ReadOnly      bool     `json:"readOnly,omitempty" doc:"Only GET requests"`
		InboxIDs      []string `json:"inboxIds,omitempty" maxItems:"100" doc:"Restrict to these inboxes (you need access to each)"`
		ExpiresInDays int      `json:"expiresInDays,omitempty" minimum:"0" maximum:"3650" doc:"0 or absent: never expires"`
	}
}

type tokenIDInput struct {
	ID string `path:"id"`
}

type createdTokenOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         CreatedToken
}

type tokenListOutput struct{ Body TokenList }

func toToken(t *store.APIToken) Token {
	return Token{
		ID: t.ID, Name: t.Name, ReadOnly: t.ReadOnly, InboxIDs: nonNil(t.InboxIDs),
		CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt, ExpiresAt: t.ExpiresAt,
	}
}

// tokenOwner refuses dev mode, whose built-in user is not stored.
func tokenOwner(ctx context.Context) (*auth.Principal, error) {
	p := auth.FromContext(ctx)
	if p.Dev {
		return nil, huma.Error409Conflict("API tokens need SSO login; they are unavailable with PIGEONBOX_AUTH=none")
	}
	return p, nil
}

func registerTokens(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "list-tokens",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/tokens",
		Summary:     "List your API tokens",
		Tags:        []string{"API tokens"},
	}, func(ctx context.Context, _ *struct{}) (*tokenListOutput, error) {
		p, err := tokenOwner(ctx)
		if err != nil {
			return &tokenListOutput{Body: TokenList{Tokens: []Token{}}}, nil //nolint:nilerr // dev mode: none
		}
		ts, err := d.Tokens.Store.ListForUser(ctx, p.User.ID)
		if err != nil {
			return nil, storeErr(err, "token")
		}
		out := &tokenListOutput{Body: TokenList{Tokens: make([]Token, 0, len(ts))}}
		for i := range ts {
			out.Body.Tokens = append(out.Body.Tokens, toToken(&ts[i]))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "create-token",
		Method:        http.MethodPost,
		Path:          Prefix + "/v1/tokens",
		Summary:       "Create an API token",
		Description:   "The token acts as you, optionally narrowed. Its secret is returned once; only a hash is stored.",
		Tags:          []string{"API tokens"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createTokenInput) (*createdTokenOutput, error) {
		p, err := tokenOwner(ctx)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(in.Body.Name)
		if name == "" {
			return nil, huma.Error422UnprocessableEntity("name must not be blank")
		}
		if err := checkTokenInboxes(ctx, in.Body.InboxIDs); err != nil {
			return nil, err
		}
		tok := &store.APIToken{UserID: p.User.ID, Name: name, ReadOnly: in.Body.ReadOnly, InboxIDs: dedupe(in.Body.InboxIDs)}
		if n := in.Body.ExpiresInDays; n > 0 {
			exp := time.Now().UTC().AddDate(0, 0, n).Truncate(time.Millisecond)
			tok.ExpiresAt = &exp
		}
		secret, err := d.Tokens.Issue(ctx, tok)
		if err != nil {
			return nil, storeErr(err, "inbox")
		}
		d.logger().InfoContext(ctx, "api token created", "user", p.User.Email, "token", tok.ID, "read_only", tok.ReadOnly, "inboxes", len(tok.InboxIDs))
		return &createdTokenOutput{CacheControl: "no-store", Body: CreatedToken{Token: toToken(tok), Secret: secret}}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "revoke-token",
		Method:        http.MethodDelete,
		Path:          Prefix + "/v1/tokens/{id}",
		Summary:       "Revoke one of your API tokens",
		Description:   "Takes effect immediately.",
		Tags:          []string{"API tokens"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tokenIDInput) (*struct{}, error) {
		p, err := tokenOwner(ctx)
		if err != nil {
			return nil, err
		}
		if err := d.Tokens.Store.Delete(ctx, p.User.ID, in.ID); err != nil {
			return nil, storeErr(err, "token")
		}
		return nil, nil
	})
}

// checkTokenInboxes refuses scopes beyond the caller's own access.
func checkTokenInboxes(ctx context.Context, ids []string) error {
	access := authz.FromContext(ctx)
	for _, id := range ids {
		if !access.Can(id, authz.View) {
			return huma.Error422UnprocessableEntity("you have no access to inbox " + id)
		}
	}
	return nil
}

func dedupe(ids []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
