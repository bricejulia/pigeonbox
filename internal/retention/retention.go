// Package retention keeps inboxes bounded: it evicts the oldest messages
// beyond an inbox's max count and deletes messages older than its TTL. Every
// operation is idempotent, so concurrent runs (several replicas) are safe.
package retention

import (
	"context"
	"log/slog"
	"time"

	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/limits"
	"github.com/bricejulia/pigeonbox/internal/store"
)

// Reasons a message was removed.
const (
	ReasonEvicted = "evicted" // over the inbox's max count
	ReasonExpired = "expired" // older than the inbox's TTL
)

// perMessageEvents is the most message.deleted events sent for one prune;
// beyond it a single inbox.pruned event tells clients to refetch.
const perMessageEvents = 20

// Service prunes inboxes.
type Service struct {
	Inboxes  store.InboxStore
	Messages store.MessageStore
	Blobs    store.BlobStore
	Limits   *limits.Service
	Events   *events.Bus
	Log      *slog.Logger
	// OnPruned, if set, observes removals (metrics).
	OnPruned func(reason string, n int)
}

// AfterInsert evicts the oldest messages of in beyond its max count. Called
// right after a message is stored, so the count never stays above the limit.
func (s *Service) AfterInsert(ctx context.Context, in *store.Inbox) error {
	l, err := s.Limits.Effective(ctx, in)
	if err != nil {
		return err
	}
	_, err = s.prune(ctx, in.ID, l.MaxMessages, time.Time{}, ReasonEvicted)
	return err
}

func (s *Service) prune(ctx context.Context, inboxID string, keep int, olderThan time.Time, reason string) (int, error) {
	deleted, err := s.Messages.Prune(ctx, inboxID, keep, olderThan)
	if err != nil || len(deleted) == 0 {
		return 0, err
	}
	keys := make([]string, 0, len(deleted))
	for _, d := range deleted {
		keys = append(keys, d.BlobKey)
	}
	// Orphan blobs are harmless: log and continue.
	if err := s.Blobs.Delete(ctx, keys...); err != nil {
		s.Log.WarnContext(ctx, "retention: delete blobs", "inbox", inboxID, "err", err)
	}
	if len(deleted) <= perMessageEvents {
		for _, d := range deleted {
			s.Events.Publish(events.Event{Kind: events.MessageDeleted, InboxID: inboxID, MessageID: d.ID})
		}
	} else {
		s.Events.Publish(events.Event{Kind: events.InboxPruned, InboxID: inboxID})
	}
	if s.OnPruned != nil {
		s.OnPruned(reason, len(deleted))
	}
	s.Log.DebugContext(ctx, "retention: pruned", "inbox", inboxID, "reason", reason, "count", len(deleted))
	return len(deleted), nil
}

// Sweep applies both rules to every inbox: messages older than the TTL are
// expired, then any excess over the max count is evicted (e.g. after the
// limit was lowered). Idempotent.
func (s *Service) Sweep(ctx context.Context, now time.Time) (expired, evicted int, err error) {
	all, err := s.Inboxes.List(ctx)
	if err != nil {
		return 0, 0, err
	}
	for i := range all {
		in := &all[i]
		l, err := s.Limits.Effective(ctx, in)
		if err != nil {
			return expired, evicted, err
		}
		n, err := s.prune(ctx, in.ID, 0, now.Add(-l.TTL), ReasonExpired)
		if err != nil {
			return expired, evicted, err
		}
		expired += n
		if n, err = s.prune(ctx, in.ID, l.MaxMessages, time.Time{}, ReasonEvicted); err != nil {
			return expired, evicted, err
		}
		evicted += n
	}
	return expired, evicted, nil
}

// Run sweeps at once, then every interval until ctx is done. Errors are
// logged and retried at the next tick.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		start := time.Now()
		expired, evicted, err := s.Sweep(ctx, start.UTC())
		switch {
		case err != nil && ctx.Err() == nil:
			s.Log.ErrorContext(ctx, "retention sweep", "err", err)
		case expired+evicted > 0:
			s.Log.InfoContext(ctx, "retention sweep", "expired", expired, "evicted", evicted, "took", time.Since(start))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
