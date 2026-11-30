package inbox

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/secret"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

func TestCreate(t *testing.T) {
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	box, _ := secret.New(bytes.Repeat([]byte{3}, secret.KeySize))
	s := &Service{Inboxes: sqlite.NewInboxStore(db), Box: box}
	ctx := context.Background()

	in, creds, err := s.Create(ctx, "  Staging  ")
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "Staging" || in.SMTPUsername != creds.Username || len(creds.Username) != 12 || len(creds.Password) != 24 {
		t.Fatalf("unexpected: %+v %+v", in, creds)
	}
	if bytes.Contains(in.SMTPPasswordEnc, []byte(creds.Password)) {
		t.Fatal("password stored in clear")
	}
	stored, err := s.Inboxes.Get(ctx, in.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pw, err := s.Password(stored); err != nil || pw != creds.Password {
		t.Fatalf("password round trip: %q %v", pw, err)
	}

	_, other, _ := s.Create(ctx, "Other")
	if other.Username == creds.Username || other.Password == creds.Password {
		t.Fatal("credentials not unique")
	}

	if _, _, err := s.Create(ctx, " "); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("empty name: %v", err)
	}
}

func TestEnsure(t *testing.T) {
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	box, _ := secret.New(bytes.Repeat([]byte{3}, secret.KeySize))
	s := &Service{Inboxes: sqlite.NewInboxStore(db), Box: box}
	ctx := context.Background()

	a, created, err := s.Ensure(ctx, "Local dev")
	if err != nil || !created {
		t.Fatalf("first ensure: created=%v err=%v", created, err)
	}
	b, created, err := s.Ensure(ctx, "local DEV")
	if err != nil || created || b.ID != a.ID {
		t.Fatalf("second ensure should reuse: created=%v id=%s err=%v", created, b.ID, err)
	}
}

func TestRandomStringAlphabet(t *testing.T) {
	s := randomString(500)
	for _, c := range s {
		if !strings.ContainsRune(passwordAlphabet, c) {
			t.Fatalf("unexpected char %q", c)
		}
	}
}

func TestRotate(t *testing.T) {
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	box, _ := secret.New(bytes.Repeat([]byte{3}, secret.KeySize))
	s := &Service{Inboxes: sqlite.NewInboxStore(db), Box: box}
	ctx := context.Background()

	in, old, _ := s.Create(ctx, "Staging")
	_, rotated, err := s.Rotate(ctx, in.ID)
	if err != nil || rotated.Username != old.Username || rotated.Password == old.Password || len(rotated.Password) != 24 {
		t.Fatalf("rotate: %+v %v", rotated, err)
	}
	stored, _ := s.Inboxes.Get(ctx, in.ID)
	if pw, _ := s.Password(stored); pw != rotated.Password {
		t.Fatal("new password not stored")
	}
	if _, _, err := s.Rotate(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}
