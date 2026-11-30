// Package inbox holds inbox use cases shared by the API and the CLI.
package inbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Service creates inboxes and manages their SMTP credentials.
type Service struct {
	Inboxes store.InboxStore
	Box     *secret.Box
}

// Credentials are the SMTP login of an inbox, in clear text.
type Credentials struct {
	Username string
	Password string
}

const passwordAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// Create makes a new inbox with generated SMTP credentials.
func (s *Service) Create(ctx context.Context, name string) (*store.Inbox, Credentials, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, Credentials{}, fmt.Errorf("%w: inbox name must not be empty", store.ErrInvalid)
	}
	// Retry on the (astronomically unlikely) username collision.
	for range 3 {
		creds := generate()
		in := &store.Inbox{
			Name:            name,
			SMTPUsername:    creds.Username,
			SMTPPasswordEnc: s.Box.Encrypt([]byte(creds.Password)),
		}
		err := s.Inboxes.Create(ctx, in)
		if errors.Is(err, store.ErrConflict) {
			continue
		}
		if err != nil {
			return nil, Credentials{}, err
		}
		return in, creds, nil
	}
	return nil, Credentials{}, errors.New("could not generate a unique SMTP username")
}

// Ensure returns the first inbox named name, creating it if none exists.
func (s *Service) Ensure(ctx context.Context, name string) (in *store.Inbox, created bool, err error) {
	all, err := s.Inboxes.List(ctx)
	if err != nil {
		return nil, false, err
	}
	for i := range all {
		if strings.EqualFold(all[i].Name, strings.TrimSpace(name)) {
			return &all[i], false, nil
		}
	}
	in, _, err = s.Create(ctx, name)
	return in, err == nil, err
}

// Password decrypts the SMTP password of in.
func (s *Service) Password(in *store.Inbox) (string, error) {
	pw, err := s.Box.Decrypt(in.SMTPPasswordEnc)
	if err != nil {
		return "", fmt.Errorf("decrypt SMTP password of inbox %s (wrong secret key?): %w", in.ID, err)
	}
	return string(pw), nil
}

func generate() Credentials {
	u := make([]byte, 6)
	_, _ = rand.Read(u)
	return Credentials{Username: hex.EncodeToString(u), Password: randomString(24)}
}

func randomString(n int) string {
	// Rejection sampling keeps the distribution uniform.
	out := make([]byte, 0, n)
	buf := make([]byte, 1)
	limit := byte(256 - 256%len(passwordAlphabet))
	for len(out) < n {
		_, _ = rand.Read(buf)
		if buf[0] < limit {
			out = append(out, passwordAlphabet[int(buf[0])%len(passwordAlphabet)])
		}
	}
	return string(out)
}

// Rotate replaces the SMTP password of an inbox; the old one stops working
// at once (SMTP AUTH reads the stored password at every login). The
// username is kept so only one setting changes in apps.
func (s *Service) Rotate(ctx context.Context, id string) (*store.Inbox, Credentials, error) {
	in, err := s.Inboxes.Get(ctx, id)
	if err != nil {
		return nil, Credentials{}, err
	}
	creds := Credentials{Username: in.SMTPUsername, Password: randomString(24)}
	in.SMTPPasswordEnc = s.Box.Encrypt([]byte(creds.Password))
	if err := s.Inboxes.Update(ctx, in); err != nil {
		return nil, Credentials{}, err
	}
	return in, creds, nil
}
