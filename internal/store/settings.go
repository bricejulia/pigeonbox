package store

import "context"

// SettingsStore persists instance-wide settings as JSON values by key.
type SettingsStore interface {
	// Get returns ErrNotFound for a key never set.
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}
