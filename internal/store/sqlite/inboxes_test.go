package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func ptr[T any](v T) *T { return &v }

func newInbox(t *testing.T, s *InboxStore, name string) *store.Inbox {
	t.Helper()
	in := &store.Inbox{Name: name, SMTPUsername: "smtp-" + name, SMTPPasswordEnc: []byte("enc")}
	if err := s.Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestInboxCRUD(t *testing.T) {
	db := openTest(t)
	s := NewInboxStore(db)
	ctx := context.Background()

	in := newInbox(t, s, "Staging")
	if in.ID == "" || in.CreatedAt.IsZero() {
		t.Fatalf("defaults not set: %+v", in)
	}

	got, err := s.GetBySMTPUsername(ctx, "smtp-Staging")
	if err != nil || got.ID != in.ID || got.Limits.MaxMessages != nil {
		t.Fatalf("get by username: %+v %v", got, err)
	}

	in.Name = "Staging EU"
	in.Limits = store.Limits{MaxMessages: ptr(10), TTL: ptr(48 * time.Hour), MaxMessageBytes: ptr(int64(1 << 20))}
	if err := s.Update(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx, in.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Staging EU" || *got.Limits.MaxMessages != 10 || *got.Limits.TTL != 48*time.Hour || *got.Limits.MaxMessageBytes != 1<<20 {
		t.Fatalf("update not persisted: %+v", got)
	}

	newInbox(t, s, "alpha")
	list, err := s.List(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "alpha" {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestInboxErrors(t *testing.T) {
	s := NewInboxStore(openTest(t))
	ctx := context.Background()
	newInbox(t, s, "a")

	dup := &store.Inbox{Name: "b", SMTPUsername: "smtp-a", SMTPPasswordEnc: []byte("x")}
	if err := s.Create(ctx, dup); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate username: want ErrConflict, got %v", err)
	}
	if _, err := s.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get missing: %v", err)
	}
	if err := s.Update(ctx, &store.Inbox{ID: "missing", SMTPUsername: "z", SMTPPasswordEnc: []byte("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	if _, err := s.Delete(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete missing: %v", err)
	}
}

func TestInboxDeleteReturnsBlobKeys(t *testing.T) {
	db := openTest(t)
	inboxes, msgs := NewInboxStore(db), NewMessageStore(db)
	ctx := context.Background()
	in := newInbox(t, inboxes, "a")
	for _, k := range []string{"b1", "b2"} {
		if err := msgs.Insert(ctx, &store.Message{InboxID: in.ID, BlobKey: k, Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	keys, err := inboxes.Delete(ctx, in.ID)
	if err != nil || len(keys) != 2 {
		t.Fatalf("keys %v err %v", keys, err)
	}
}
