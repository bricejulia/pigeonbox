package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// TokenPrefix starts every API token, so leaked tokens are easy to spot
// (e.g. by secret scanners).
const TokenPrefix = "pbx_"

// touchTokenEvery limits last-used writes.
const touchTokenEvery = time.Minute

// ErrInvalidToken means the bearer token is unknown, expired or its owner
// cannot log in.
var ErrInvalidToken = errors.New("invalid API token")

// Tokens issues and resolves personal API tokens.
type Tokens struct {
	Store store.TokenStore
	Users store.UserStore
	Now   func() time.Time
}

func (t *Tokens) now() time.Time {
	if t.Now != nil {
		return t.Now().UTC()
	}
	return time.Now().UTC()
}

// Issue stores tok and returns its secret, shown once.
func (t *Tokens) Issue(ctx context.Context, tok *store.APIToken) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	secret := TokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	if err := t.Store.Create(ctx, tok, hashToken(secret)); err != nil {
		return "", err
	}
	return secret, nil
}

// Resolve returns the token and its active owner.
func (t *Tokens) Resolve(ctx context.Context, secret string) (*store.User, *store.APIToken, error) {
	if !strings.HasPrefix(secret, TokenPrefix) {
		return nil, nil, ErrInvalidToken
	}
	tok, err := t.Store.GetByHash(ctx, hashToken(secret))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}
	now := t.now()
	if tok.ExpiresAt != nil && !now.Before(*tok.ExpiresAt) {
		return nil, nil, ErrInvalidToken
	}
	u, err := t.Users.Get(ctx, tok.UserID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !u.Active) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}
	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) >= touchTokenEvery {
		_ = t.Store.Touch(ctx, tok.ID, now) // best effort: never fail a request on it
	}
	return u, tok, nil
}

// bearer extracts a bearer token from an Authorization header value.
func bearer(h string) (string, bool) {
	scheme, tok, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(tok), true
}
