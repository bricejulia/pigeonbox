// Package store defines storage interfaces shared by pigeonbox components.
// Implementations live in subpackages (sqlite today; Postgres/S3 later).
//
// Replica-ready rule: implementations must not keep process-local state.
package store

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a write violates a uniqueness constraint.
var ErrConflict = errors.New("conflict")

// ErrInvalid is returned for malformed input such as a bad page cursor.
var ErrInvalid = errors.New("invalid input")

// BlobStore holds raw message sources (.eml) by key.
type BlobStore interface {
	// Put stores the content of r under key, replacing any existing blob.
	Put(ctx context.Context, key string, r io.Reader) error
	// Get returns a reader for the blob. Callers must close it.
	// It returns ErrNotFound if key does not exist.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete removes blobs. Missing keys are ignored.
	Delete(ctx context.Context, keys ...string) error
}
