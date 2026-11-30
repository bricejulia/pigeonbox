// Package limits resolves the retention and size limits of inboxes: per-inbox
// overrides over instance-wide defaults (editable by admins), never above the
// SMTP server's hard size cap.
package limits

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// Values is a complete set of limits.
type Values struct {
	MaxMessages     int           `json:"maxMessages"`
	TTL             time.Duration `json:"ttl"`
	MaxMessageBytes int64         `json:"maxMessageBytes"`
}

// Defaults apply until an admin changes them.
var Defaults = Values{MaxMessages: 1000, TTL: 7 * 24 * time.Hour, MaxMessageBytes: 25 << 20}

// Ranges accepted for every limit.
const (
	MinMessages = 1
	MaxMessages = 1_000_000
	MinTTL      = time.Minute
	MaxTTL      = 365 * 24 * time.Hour
	MinBytes    = 1 << 10
)

const settingsKey = "limits"

// Service reads and writes limits.
type Service struct {
	Settings store.SettingsStore
	// Cap is the SMTP server's global size limit (--smtp-max-message-bytes).
	Cap int64
}

// Validate checks every field of v against the allowed ranges.
func (s *Service) Validate(v Values) error {
	return s.validate(store.Limits{MaxMessages: &v.MaxMessages, TTL: &v.TTL, MaxMessageBytes: &v.MaxMessageBytes})
}

// ValidateOverride checks the fields set in o.
func (s *Service) ValidateOverride(o store.Limits) error { return s.validate(o) }

func (s *Service) validate(o store.Limits) error {
	var errs []error
	if o.MaxMessages != nil && (*o.MaxMessages < MinMessages || *o.MaxMessages > MaxMessages) {
		errs = append(errs, fmt.Errorf("max messages must be between %d and %d", MinMessages, MaxMessages))
	}
	if o.TTL != nil && (*o.TTL < MinTTL || *o.TTL > MaxTTL) {
		errs = append(errs, errors.New("retention must be between 1 minute and 365 days"))
	}
	if o.MaxMessageBytes != nil && (*o.MaxMessageBytes < MinBytes || *o.MaxMessageBytes > s.Cap) {
		errs = append(errs, fmt.Errorf("max message size must be between %d and %d bytes (server limit)", MinBytes, s.Cap))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", store.ErrInvalid, err)
	}
	return nil
}

// Global returns the instance-wide defaults.
func (s *Service) Global(ctx context.Context) (Values, error) {
	v := Defaults
	raw, err := s.Settings.Get(ctx, settingsKey)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return Values{}, err
	default:
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return Values{}, fmt.Errorf("stored limits: %w", err)
		}
	}
	v.MaxMessageBytes = min(v.MaxMessageBytes, s.Cap)
	return v, nil
}

// SetGlobal replaces the instance-wide defaults.
func (s *Service) SetGlobal(ctx context.Context, v Values) error {
	if err := s.Validate(v); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Settings.Set(ctx, settingsKey, string(b))
}

// Effective resolves the limits of in.
func (s *Service) Effective(ctx context.Context, in *store.Inbox) (Values, error) {
	v, err := s.Global(ctx)
	if err != nil {
		return Values{}, err
	}
	if o := in.Limits.MaxMessages; o != nil {
		v.MaxMessages = *o
	}
	if o := in.Limits.TTL; o != nil {
		v.TTL = *o
	}
	if o := in.Limits.MaxMessageBytes; o != nil {
		v.MaxMessageBytes = min(*o, s.Cap)
	}
	return v, nil
}
