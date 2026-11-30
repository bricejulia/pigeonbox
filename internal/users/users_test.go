package users

import (
	"context"
	"errors"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

func newService(t *testing.T) *Service {
	t.Helper()
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Service{Users: sqlite.NewUserStore(db)}
}

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{" Bob@Example.TEST ": "bob@example.test", "a+b@x.io": "a+b@x.io"} {
		if got, err := NormalizeEmail(in); err != nil || got != want {
			t.Errorf("%q → %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "bob", "Bob <bob@x.test>", "a@b.test, c@d.test"} {
		if _, err := NormalizeEmail(bad); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCreate(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	u, err := s.Create(ctx, "Alice@X.test", " Alice ", "")
	if err != nil || u.Email != "alice@x.test" || u.Name != "Alice" || u.Role != store.RoleMember || !u.Active || !u.Pending() {
		t.Fatalf("%+v %v", u, err)
	}
	if _, err := s.Create(ctx, "alice@x.test", "", ""); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := s.Create(ctx, "b@x.test", "", "owner"); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("bad role: %v", err)
	}
}

func TestEnsureAdmin(t *testing.T) {
	s := newService(t)
	ctx := context.Background()

	u, res, err := s.EnsureAdmin(ctx, "root@x.test")
	if err != nil || res != Created || u.Role != store.RoleAdmin {
		t.Fatalf("create: %v %v %+v", res, err, u)
	}
	if _, res, _ := s.EnsureAdmin(ctx, "ROOT@x.test"); res != Unchanged {
		t.Fatalf("idempotent: %v", res)
	}

	m, _ := s.Create(ctx, "member@x.test", "", store.RoleMember)
	if _, res, _ := s.EnsureAdmin(ctx, "member@x.test"); res != Promoted {
		t.Fatalf("promote: %v", res)
	}
	got, _ := s.Users.Get(ctx, m.ID)
	if got.Role != store.RoleAdmin {
		t.Fatal("not promoted")
	}

	// Deactivated admins stay deactivated.
	got.Active = false
	_ = s.Users.Update(ctx, got)
	if u, res, _ := s.EnsureAdmin(ctx, "member@x.test"); res != Unchanged || u.Active {
		t.Fatalf("reactivated: %v %+v", res, u)
	}
	all, _ := s.Users.List(ctx)
	if len(all) != 2 {
		t.Fatalf("duplicates: %d", len(all))
	}
}

func TestUpdateAndDeleteKeepAnAdmin(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	root, _, _ := s.EnsureAdmin(ctx, "root@x.test")
	m, _ := s.Create(ctx, "m@x.test", "", store.RoleMember)

	member, off := store.RoleMember, false
	if _, err := s.Update(ctx, root.ID, Patch{Role: &member}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin: %v", err)
	}
	if _, err := s.Update(ctx, root.ID, Patch{Active: &off}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("deactivate last admin: %v", err)
	}
	if err := s.Delete(ctx, root.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete last admin: %v", err)
	}

	admin, name := store.RoleAdmin, " Mia "
	if u, err := s.Update(ctx, m.ID, Patch{Role: &admin, Name: &name}); err != nil || u.Role != store.RoleAdmin || u.Name != "Mia" {
		t.Fatalf("promote: %+v %v", u, err)
	}
	if _, err := s.Update(ctx, root.ID, Patch{Role: &member}); err != nil {
		t.Fatalf("demote with another admin: %v", err)
	}
	bad := store.Role("owner")
	if _, err := s.Update(ctx, m.ID, Patch{Role: &bad}); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("bad role: %v", err)
	}
	if err := s.Delete(ctx, root.ID); err != nil {
		t.Fatal(err)
	}
}
