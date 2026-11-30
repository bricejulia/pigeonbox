package sqlite

import (
	"context"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// SettingsStore implements store.SettingsStore.
type SettingsStore struct {
	db *DB
}

var _ store.SettingsStore = (*SettingsStore)(nil)

// NewSettingsStore returns a SettingsStore backed by db.
func NewSettingsStore(db *DB) *SettingsStore { return &SettingsStore{db: db} }

// Get implements store.SettingsStore.
func (s *SettingsStore) Get(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.Read.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v, mapErr(err)
}

// Set implements store.SettingsStore.
func (s *SettingsStore) Set(ctx context.Context, key, value string) error {
	_, err := s.db.Write.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
