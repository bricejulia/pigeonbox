// Package events is the in-process pub/sub that fans out message changes to
// live clients (SSE). It is the only process-local state allowed by the
// replica-ready rule; a multi-replica backend would replace it with Postgres
// LISTEN/NOTIFY behind the same API.
package events

import (
	"context"
	"sync"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// Kind identifies an event.
type Kind string

// Event kinds.
const (
	MessageCreated Kind = "message.created"
	MessageDeleted Kind = "message.deleted"
	MessageRead    Kind = "message.read"
	InboxCleared   Kind = "inbox.cleared"
	// InboxPruned means many messages of an inbox were removed by retention:
	// clients refetch instead of receiving one event per message.
	InboxPruned Kind = "inbox.pruned"
	// InboxChanged means an inbox was created, renamed or deleted.
	InboxChanged Kind = "inbox.changed"
	// AccessChanged means UserID's grants or global role changed: their
	// streams close so clients reconnect with fresh access.
	AccessChanged Kind = "access.changed"
)

// Event is a change to an inbox's messages.
type Event struct {
	Kind      Kind
	InboxID   string
	MessageID string
	// Message is set for MessageCreated.
	Message *store.Message
	// IsRead is the new state for MessageRead.
	IsRead bool
	// UserID is set for AccessChanged.
	UserID string
	// Deleted is set for InboxChanged when the inbox was deleted.
	Deleted bool
}

// SubscriberBuffer is how many events a subscriber may lag behind before it
// is dropped.
const SubscriberBuffer = 256

// Bus delivers every published event to every matching subscriber. A nil
// *Bus is valid and drops events.
type Bus struct {
	mu     sync.Mutex
	subs   map[*subscription]struct{}
	closed bool
}

type subscription struct {
	ch     chan Event
	filter func(Event) bool
}

// New returns an empty bus.
func New() *Bus { return &Bus{subs: map[*subscription]struct{}{}} }

// Publish never blocks. A subscriber whose buffer is full is dropped (its
// channel closed) so it reconnects and resynchronises instead of silently
// missing events.
func (b *Bus) Publish(e Event) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		if s.filter != nil && !s.filter(e) {
			continue
		}
		select {
		case s.ch <- e:
		default:
			b.remove(s)
		}
	}
}

// Subscribe returns a channel of events accepted by filter (nil = all). The
// channel is closed when ctx is done, the subscriber falls behind, or the bus
// is closed.
func (b *Bus) Subscribe(ctx context.Context, filter func(Event) bool) <-chan Event {
	s := &subscription{ch: make(chan Event, SubscriberBuffer), filter: filter}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		close(s.ch)
		return s.ch
	}
	b.subs[s] = struct{}{}
	b.mu.Unlock()

	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.remove(s)
	})
	return s.ch
}

// Close ends every subscription; later subscriptions are closed at once.
// It lets the HTTP server shut down without waiting for open streams.
func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for s := range b.subs {
		b.remove(s)
	}
}

// remove must be called with mu held.
func (b *Bus) remove(s *subscription) {
	if _, ok := b.subs[s]; ok {
		delete(b.subs, s)
		close(s.ch)
	}
}
