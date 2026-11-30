package retention

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/store"
	"github.com/bricejulia/pigeonbox/internal/store/sqlite"
)

type env struct {
	svc     *Service
	inboxes *sqlite.InboxStore
	bus     *events.Bus
	pruned  map[string]int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{inboxes: sqlite.NewInboxStore(db), bus: events.New(), pruned: map[string]int{}}
	e.svc = &Service{
		Inboxes:  e.inboxes,
		Messages: sqlite.NewMessageStore(db), Blobs: sqlite.NewBlobStore(db),
		Limits: &limits.Service{Settings: sqlite.NewSettingsStore(db), Cap: 25 << 20},
		Events: e.bus, Log: slog.New(slog.DiscardHandler),
		OnPruned: func(reason string, n int) { e.pruned[reason] += n },
	}
	return e
}

func (e *env) inbox(t *testing.T, maxMessages int) *store.Inbox {
	t.Helper()
	in := &store.Inbox{Name: "I", SMTPUsername: fmt.Sprint(time.Now().UnixNano()), SMTPPasswordEnc: []byte{1}}
	if maxMessages > 0 {
		in.Limits.MaxMessages = &maxMessages
	}
	if err := e.inboxes.Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	return in
}

func (e *env) add(t *testing.T, in *store.Inbox, at time.Time) *store.Message {
	t.Helper()
	ctx := context.Background()
	m := &store.Message{InboxID: in.ID, BlobKey: fmt.Sprintf("b-%d", at.UnixNano()), ReceivedAt: at}
	if err := e.svc.Blobs.Put(ctx, m.BlobKey, bytes.NewReader([]byte("x"))); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Messages.Insert(ctx, m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAfterInsertEvictsOldest(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	in := e.inbox(t, 3)
	sub := e.bus.Subscribe(ctx, nil)
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)

	var first *store.Message
	for i := range 5 {
		m := e.add(t, in, base.Add(time.Duration(i)*time.Second))
		if i == 0 {
			first = m
		}
		if err := e.svc.AfterInsert(ctx, in); err != nil {
			t.Fatal(err)
		}
		page, _ := e.svc.Messages.List(ctx, store.ListQuery{InboxID: in.ID})
		if want := min(i+1, 3); len(page.Messages) != want {
			t.Fatalf("after insert %d: %d messages, want %d", i, len(page.Messages), want)
		}
	}
	if _, err := e.svc.Blobs.Get(ctx, first.BlobKey); err == nil {
		t.Fatal("evicted blob kept")
	}
	if e.pruned[ReasonEvicted] != 2 {
		t.Fatalf("pruned: %v", e.pruned)
	}
	deleted := 0
	for len(sub) > 0 {
		if ev := <-sub; ev.Kind == events.MessageDeleted {
			deleted++
		}
	}
	if deleted != 2 {
		t.Fatalf("message.deleted events: %d", deleted)
	}
}

func TestManyEvictionsSendOnePrunedEvent(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	in := e.inbox(t, 0)
	base := time.Now().UTC().Add(-time.Hour)
	for i := range 30 {
		e.add(t, in, base.Add(time.Duration(i)*time.Second))
	}
	five := 5
	in.Limits.MaxMessages = &five
	sub := e.bus.Subscribe(ctx, nil)
	if err := e.svc.AfterInsert(ctx, in); err != nil {
		t.Fatal(err)
	}
	if len(sub) != 1 || (<-sub).Kind != events.InboxPruned {
		t.Fatal("expected a single inbox.pruned event for 25 evictions")
	}
}

func TestSweep(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	day := 24 * time.Hour

	a := e.inbox(t, 0) // defaults: 7 days, 1000
	old := e.add(t, a, now.Add(-8*day))
	fresh := e.add(t, a, now.Add(-6*day))

	b := e.inbox(t, 2) // count limit lowered after the fact
	for i := range 4 {
		e.add(t, b, now.Add(-time.Duration(i)*time.Minute))
	}

	expired, evicted, err := e.svc.Sweep(ctx, now)
	if err != nil || expired != 1 || evicted != 2 {
		t.Fatalf("sweep: expired=%d evicted=%d err=%v", expired, evicted, err)
	}
	if _, err := e.svc.Messages.Get(ctx, old.ID); err == nil {
		t.Fatal("8-day-old message kept")
	}
	if _, err := e.svc.Messages.Get(ctx, fresh.ID); err != nil {
		t.Fatal("6-day-old message deleted")
	}
	// Idempotent.
	if x, y, _ := e.svc.Sweep(ctx, now); x+y != 0 {
		t.Fatalf("second sweep removed %d", x+y)
	}
	if e.pruned[ReasonExpired] != 1 || e.pruned[ReasonEvicted] != 2 {
		t.Fatalf("metrics hook: %v", e.pruned)
	}
}

func TestRunSweepsAtStartup(t *testing.T) {
	e := newEnv(t)
	in := e.inbox(t, 0)
	old := e.add(t, in, time.Now().UTC().Add(-30*24*time.Hour))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.svc.Run(ctx, time.Hour); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := e.svc.Messages.Get(context.Background(), old.ID); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not swept at startup")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}
