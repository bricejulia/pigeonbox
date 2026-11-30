package authz

import (
	"testing"

	"github.com/bricejulia/pigeonbox/internal/store"
)

func TestCan(t *testing.T) {
	member := &Access{Roles: map[string]store.InboxRole{"v": store.InboxViewer, "m": store.InboxManager}}
	admin := &Access{Admin: true}
	for _, tc := range []struct {
		a     *Access
		inbox string
		level Level
		want  bool
	}{
		{member, "v", View, true},
		{member, "v", Manage, false},
		{member, "m", View, true},
		{member, "m", Manage, true},
		{member, "x", View, false},
		{member, "x", Manage, false},
		{admin, "x", Manage, true},
		{nil, "v", View, false},
		{&Access{}, "v", View, false},
	} {
		if got := tc.a.Can(tc.inbox, tc.level); got != tc.want {
			t.Errorf("%+v.Can(%s, %d) = %v", tc.a, tc.inbox, tc.level, got)
		}
	}
	if admin.Role("x") != store.InboxManager || member.Role("v") != store.InboxViewer || member.Role("x") != "" {
		t.Fatal("Role")
	}
}
