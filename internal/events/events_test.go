package events

import (
	"context"
	"testing"
	"time"
)

func recv(t *testing.T, ch <-chan Event) (Event, bool) {
	t.Helper()
	select {
	case e, ok := <-ch:
		return e, ok
	case <-time.After(time.Second):
		t.Fatal("timeout")
		return Event{}, false
	}
}

func TestPublishFilter(t *testing.T) {
	b := New()
	all := b.Subscribe(t.Context(), nil)
	onlyA := b.Subscribe(t.Context(), func(e Event) bool { return e.InboxID == "a" })

	b.Publish(Event{Kind: MessageCreated, InboxID: "b", MessageID: "1"})
	b.Publish(Event{Kind: MessageCreated, InboxID: "a", MessageID: "2"})

	if e, _ := recv(t, all); e.MessageID != "1" {
		t.Fatalf("all first: %+v", e)
	}
	if e, _ := recv(t, all); e.MessageID != "2" {
		t.Fatalf("all second: %+v", e)
	}
	if e, _ := recv(t, onlyA); e.MessageID != "2" {
		t.Fatalf("filtered: %+v", e)
	}
	select {
	case e := <-onlyA:
		t.Fatalf("unexpected %+v", e)
	default:
	}
}

func TestUnsubscribeOnContext(t *testing.T) {
	b := New()
	ctx, cancel := context.WithCancel(t.Context())
	ch := b.Subscribe(ctx, nil)
	cancel()
	if _, ok := recv(t, ch); ok {
		t.Fatal("channel should close")
	}
	b.Publish(Event{Kind: MessageRead}) // must not panic on closed channel
}

func TestSlowSubscriberDropped(t *testing.T) {
	b := New()
	slow := b.Subscribe(t.Context(), nil)
	for range SubscriberBuffer + 1 {
		b.Publish(Event{Kind: MessageCreated})
	}
	n := 0
	for range slow {
		n++
	}
	if n != SubscriberBuffer {
		t.Fatalf("got %d buffered events before close", n)
	}
}

func TestClose(t *testing.T) {
	b := New()
	ch := b.Subscribe(t.Context(), nil)
	b.Close()
	if _, ok := recv(t, ch); ok {
		t.Fatal("open after Close")
	}
	if _, ok := recv(t, b.Subscribe(t.Context(), nil)); ok {
		t.Fatal("subscribe after Close must be closed")
	}
}

func TestNilBus(t *testing.T) {
	var b *Bus
	b.Publish(Event{Kind: MessageCreated})
}
