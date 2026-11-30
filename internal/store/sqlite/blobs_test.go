package sqlite

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func readBlob(t *testing.T, s *BlobStore, key string) []byte {
	t.Helper()
	rc, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBlobRoundTrip(t *testing.T) {
	db := openTest(t)
	s := NewBlobStore(db)
	ctx := context.Background()

	// Typical email: headers + repetitive HTML compress well.
	raw := []byte("Subject: hello\r\nFrom: a@example.com\r\n\r\n" + strings.Repeat("<p>Hello pigeonbox</p>\r\n", 2000))
	if err := s.Put(ctx, "k1", bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	if got := readBlob(t, s, "k1"); !bytes.Equal(got, raw) {
		t.Fatal("round-trip mismatch")
	}

	var stored, size int
	if err := db.Read.QueryRowContext(ctx, `SELECT length(data), size FROM blobs WHERE key = 'k1'`).Scan(&stored, &size); err != nil {
		t.Fatal(err)
	}
	if size != len(raw) {
		t.Fatalf("size %d, want %d", size, len(raw))
	}
	t.Logf("compression: %d → %d bytes (%.1f%%)", size, stored, 100*float64(stored)/float64(size))
	if stored >= size/2 {
		t.Fatalf("expected at least 2x compression, got %d → %d", size, stored)
	}
}

func TestBlobPutReplaces(t *testing.T) {
	s := NewBlobStore(openTest(t))
	ctx := context.Background()
	for _, v := range []string{"first", "second"} {
		if err := s.Put(ctx, "k", strings.NewReader(v)); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(readBlob(t, s, "k")); got != "second" {
		t.Fatalf("got %q", got)
	}
}

func TestBlobEmptyContent(t *testing.T) {
	s := NewBlobStore(openTest(t))
	if err := s.Put(context.Background(), "empty", strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	if got := readBlob(t, s, "empty"); len(got) != 0 {
		t.Fatalf("got %d bytes", len(got))
	}
}

func TestBlobDeleteAndNotFound(t *testing.T) {
	s := NewBlobStore(openTest(t))
	ctx := context.Background()
	for _, k := range []string{"a", "b", "c"} {
		if err := s.Put(ctx, k, strings.NewReader(k)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(ctx, "a", "b", "missing"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"a", "b", "missing"} {
		if _, err := s.Get(ctx, k); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: want ErrNotFound, got %v", k, err)
		}
	}
	if got := string(readBlob(t, s, "c")); got != "c" {
		t.Fatalf("c: %q", got)
	}
}

func TestBlobRejectsEmptyKey(t *testing.T) {
	if err := NewBlobStore(openTest(t)).Put(context.Background(), "", strings.NewReader("x")); err == nil {
		t.Fatal("expected error")
	}
}
