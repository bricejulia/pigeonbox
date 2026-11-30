package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// encoder is safe for concurrent EncodeAll calls.
var encoder, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(1))

// BlobStore stores blobs zstd-compressed in the blobs table.
type BlobStore struct {
	db *DB
}

var _ store.BlobStore = (*BlobStore)(nil)

// NewBlobStore returns a BlobStore backed by db.
func NewBlobStore(db *DB) *BlobStore { return &BlobStore{db: db} }

// Put implements store.BlobStore. The input is buffered in memory, which is
// bounded by the SMTP message size limit.
func (s *BlobStore) Put(ctx context.Context, key string, r io.Reader) error {
	if key == "" {
		return errors.New("blob key must not be empty")
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read blob: %w", err)
	}
	data := encoder.EncodeAll(raw, make([]byte, 0, len(raw)/2))
	_, err = s.db.Write.ExecContext(ctx,
		`INSERT INTO blobs (key, data, size, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (key) DO UPDATE SET data = excluded.data, size = excluded.size`,
		key, data, len(raw), time.Now().UnixMilli())
	return err
}

// Get implements store.BlobStore. Decompression is streamed.
func (s *BlobStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	var data []byte
	err := s.db.Read.QueryRowContext(ctx, `SELECT data FROM blobs WHERE key = ?`, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	dec, err := zstd.NewReader(bytes.NewReader(data), zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	return dec.IOReadCloser(), nil
}

// Delete implements store.BlobStore.
func (s *BlobStore) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	_, err := s.db.Write.ExecContext(ctx, `DELETE FROM blobs WHERE key IN (`+placeholders+`)`, args...) //nolint:gosec // only placeholders are concatenated
	return err
}
