package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestTokenStoreAndInboxDelete(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	users, inboxes, tokens := NewUserStore(db), NewInboxStore(db), NewTokenStore(db)
	u := &store.User{Email: "a@x.test", Active: true}
	_ = users.Create(ctx, u)
	a := &store.Inbox{Name: "A", SMTPUsername: "a", SMTPPasswordEnc: []byte{1}}
	b := &store.Inbox{Name: "B", SMTPUsername: "b", SMTPPasswordEnc: []byte{1}}
	_ = inboxes.Create(ctx, a)
	_ = inboxes.Create(ctx, b)

	onlyA := &store.APIToken{UserID: u.ID, Name: "only A", InboxIDs: []string{a.ID}}
	both := &store.APIToken{UserID: u.ID, Name: "A+B", InboxIDs: []string{a.ID, b.ID}}
	all := &store.APIToken{UserID: u.ID, Name: "all", ReadOnly: true}
	for i, tk := range []*store.APIToken{onlyA, both, all} {
		if err := tokens.Create(ctx, tk, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := tokens.GetByHash(ctx, []byte{1})
	if err != nil || got.Name != "A+B" || len(got.InboxIDs) != 2 {
		t.Fatalf("by hash: %+v %v", got, err)
	}
	if err := tokens.Create(ctx, &store.APIToken{UserID: u.ID, Name: "bad", InboxIDs: []string{"nope"}}, []byte{9}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown inbox scope: %v", err)
	}

	if _, err := inboxes.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.GetByHash(ctx, []byte{0}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("token scoped only to the deleted inbox must be gone (else it would widen to all): %v", err)
	}
	if got, _ := tokens.GetByHash(ctx, []byte{1}); got == nil || len(got.InboxIDs) != 1 || got.InboxIDs[0] != b.ID {
		t.Fatalf("A+B token keeps B: %+v", got)
	}
	if got, _ := tokens.GetByHash(ctx, []byte{2}); got == nil || len(got.InboxIDs) != 0 {
		t.Fatal("unscoped token unaffected")
	}
	list, _ := tokens.ListForUser(ctx, u.ID)
	if len(list) != 2 {
		t.Fatalf("list: %d", len(list))
	}
	if err := tokens.Delete(ctx, "other-user", list[0].ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete other user's token: %v", err)
	}
}
