package limits

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

func newService(t *testing.T, cap int64) *Service {
	t.Helper()
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Service{Settings: sqlite.NewSettingsStore(db), Cap: cap}
}

func TestGlobalDefaultsAndUpdate(t *testing.T) {
	ctx := context.Background()
	s := newService(t, 25<<20)
	if g, err := s.Global(ctx); err != nil || g != Defaults {
		t.Fatalf("defaults: %+v %v", g, err)
	}
	want := Values{MaxMessages: 50, TTL: 24 * time.Hour, MaxMessageBytes: 5 << 20}
	if err := s.SetGlobal(ctx, want); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Global(ctx); g != want {
		t.Fatalf("stored: %+v", g)
	}
	// A lower server cap wins over stored defaults.
	s.Cap = 1 << 20
	if g, _ := s.Global(ctx); g.MaxMessageBytes != 1<<20 {
		t.Fatalf("cap: %d", g.MaxMessageBytes)
	}
}

func TestValidate(t *testing.T) {
	s := newService(t, 25<<20)
	for _, v := range []Values{
		{MaxMessages: 0, TTL: time.Hour, MaxMessageBytes: 1 << 20},
		{MaxMessages: 10, TTL: time.Second, MaxMessageBytes: 1 << 20},
		{MaxMessages: 10, TTL: 400 * 24 * time.Hour, MaxMessageBytes: 1 << 20},
		{MaxMessages: 10, TTL: time.Hour, MaxMessageBytes: 100},
		{MaxMessages: 10, TTL: time.Hour, MaxMessageBytes: 26 << 20},
	} {
		if err := s.SetGlobal(context.Background(), v); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%+v accepted: %v", v, err)
		}
	}
}

func TestEffective(t *testing.T) {
	ctx := context.Background()
	s := newService(t, 10<<20)
	n, ttl, big := 5, time.Hour, int64(50<<20)
	in := &store.Inbox{Limits: store.Limits{MaxMessages: &n, TTL: &ttl, MaxMessageBytes: &big}}
	e, err := s.Effective(ctx, in)
	if err != nil || e.MaxMessages != 5 || e.TTL != time.Hour || e.MaxMessageBytes != 10<<20 {
		t.Fatalf("effective: %+v %v", e, err)
	}
	e, _ = s.Effective(ctx, &store.Inbox{})
	if e.MaxMessages != 1000 || e.TTL != 7*24*time.Hour || e.MaxMessageBytes != 10<<20 {
		t.Fatalf("defaults with lower cap: %+v", e)
	}
}
