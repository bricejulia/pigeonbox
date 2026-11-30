package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestGrantStore(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	users, inboxes, grants := NewUserStore(db), NewInboxStore(db), NewGrantStore(db)

	alice := &store.User{Email: "alice@x.test", Name: "Alice", Active: true}
	bob := &store.User{Email: "bob@x.test", Active: true}
	for _, u := range []*store.User{alice, bob} {
		if err := users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	in := &store.Inbox{Name: "Staging", SMTPUsername: "s", SMTPPasswordEnc: []byte{1}}
	if err := inboxes.Create(ctx, in); err != nil {
		t.Fatal(err)
	}

	if err := grants.Set(ctx, &store.Grant{InboxID: in.ID, UserID: bob.ID, Role: store.InboxViewer, GrantedBy: alice.ID}); err != nil {
		t.Fatal(err)
	}
	if err := grants.Set(ctx, &store.Grant{InboxID: in.ID, UserID: alice.ID, Role: store.InboxManager}); err != nil {
		t.Fatal(err)
	}
	// Upsert changes the role.
	if err := grants.Set(ctx, &store.Grant{InboxID: in.ID, UserID: bob.ID, Role: store.InboxManager}); err != nil {
		t.Fatal(err)
	}
	roles, err := grants.ForUser(ctx, bob.ID)
	if err != nil || roles[in.ID] != store.InboxManager || len(roles) != 1 {
		t.Fatalf("for user: %v %v", roles, err)
	}
	ms, err := grants.Members(ctx, in.ID)
	if err != nil || len(ms) != 2 || ms[0].Email != "alice@x.test" || ms[0].Name != "Alice" || !ms[0].Active || ms[1].GrantedBy != "" {
		t.Fatalf("members: %+v %v", ms, err)
	}

	if err := grants.Set(ctx, &store.Grant{InboxID: "nope", UserID: bob.ID, Role: store.InboxViewer}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown inbox: %v", err)
	}
	if err := grants.Delete(ctx, in.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := grants.Delete(ctx, in.ID, bob.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	// Deleting the inbox removes its grants.
	if _, err := inboxes.Delete(ctx, in.ID); err != nil {
		t.Fatal(err)
	}
	if roles, _ := grants.ForUser(ctx, alice.ID); len(roles) != 0 {
		t.Fatalf("grants survive inbox: %v", roles)
	}
}
