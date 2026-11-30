package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestUserStore(t *testing.T) {
	ctx := context.Background()
	s := NewUserStore(openTest(t))

	u := &store.User{Email: "Alice@Example.test", Active: true}
	if err := s.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if u.ID == "" || u.Role != store.RoleMember {
		t.Fatalf("defaults: %+v", u)
	}
	if err := s.Create(ctx, &store.User{Email: "alice@example.TEST"}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate email (case-insensitive): %v", err)
	}
	if err := s.Create(ctx, &store.User{Email: "bob@example.test"}); err != nil {
		t.Fatalf("second pending user: %v", err)
	}

	got, err := s.GetByEmail(ctx, "alice@example.test")
	if err != nil || got.ID != u.ID || !got.Pending() || !got.Active {
		t.Fatalf("by email: %+v %v", got, err)
	}

	at := time.UnixMilli(1_700_000_000_000).UTC()
	if err := s.RecordLogin(ctx, u.ID, "https://idp", "sub-1", "Alice", at); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetByOIDC(ctx, "https://idp", "sub-1")
	if err != nil || got.ID != u.ID || got.Name != "Alice" || got.Pending() || !got.LastLoginAt.Equal(at) {
		t.Fatalf("after first login: %+v %v", got, err)
	}
	// Same identity again; empty name keeps the stored one.
	if err := s.RecordLogin(ctx, u.ID, "https://idp", "sub-1", "", at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, u.ID); got.Name != "Alice" || !got.LastLoginAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("second login: %+v", got)
	}
	// Another identity claiming the same user is refused.
	if err := s.RecordLogin(ctx, u.ID, "https://idp", "sub-2", "Mallory", at); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("takeover: %v", err)
	}
	if err := s.RecordLogin(ctx, "missing", "i", "s", "", at); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}

	got.Role, got.Active = store.RoleAdmin, false
	if err := s.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	all, err := s.List(ctx)
	if err != nil || len(all) != 2 || all[0].Role != store.RoleAdmin || all[0].Active {
		t.Fatalf("list: %+v %v", all, err)
	}
	if err := s.Delete(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted: %v", err)
	}
}
