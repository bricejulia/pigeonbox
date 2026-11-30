package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"

	"github.com/bricejulia/pigeonbox/internal/auth"
	"github.com/bricejulia/pigeonbox/internal/authz"
	"github.com/bricejulia/pigeonbox/internal/events"
)

// heartbeatInterval keeps idle streams alive through proxies (most drop
// idle connections after 60s).
var heartbeatInterval = 25 * time.Second

// StreamReady is sent first on every connection. Clients must refetch what
// they display: events missed while disconnected are not replayed.
type StreamReady struct {
	ServerTime time.Time `json:"serverTime"`
}

// MessageCreatedEvent is sent when a message is caught.
type MessageCreatedEvent struct {
	Message MessageSummary `json:"message"`
}

// MessageDeletedEvent is sent when a message is deleted.
type MessageDeletedEvent struct {
	ID      string `json:"id"`
	InboxID string `json:"inboxId"`
}

// MessageReadEvent is sent when a message's shared read state changes.
type MessageReadEvent struct {
	ID      string `json:"id"`
	InboxID string `json:"inboxId"`
	IsRead  bool   `json:"isRead"`
}

// InboxPrunedEvent is sent when retention removed many messages of an
// inbox at once: refetch its messages.
type InboxPrunedEvent struct {
	InboxID string `json:"inboxId"`
}

// InboxClearedEvent is sent when every message of an inbox is deleted.
type InboxClearedEvent struct {
	InboxID string `json:"inboxId"`
}

type eventsInput struct {
	Inbox string `query:"inbox" doc:"Only stream events of this inbox"`
}

func toSSE(e events.Event) any {
	switch e.Kind {
	case events.MessageCreated:
		if e.Message == nil {
			return nil
		}
		return MessageCreatedEvent{Message: summary(e.Message)}
	case events.MessageDeleted:
		return MessageDeletedEvent{ID: e.MessageID, InboxID: e.InboxID}
	case events.MessageRead:
		return MessageReadEvent{ID: e.MessageID, InboxID: e.InboxID, IsRead: e.IsRead}
	case events.InboxCleared:
		return InboxClearedEvent{InboxID: e.InboxID}
	case events.InboxPruned:
		return InboxPrunedEvent{InboxID: e.InboxID}
	case events.InboxChanged:
		return InboxChangedEvent{InboxID: e.InboxID, Deleted: e.Deleted}
	}
	return nil
}

func registerEvents(a huma.API, d Deps) {
	sse.Register(a, huma.Operation{
		OperationID: "stream-events",
		Method:      http.MethodGet,
		Path:        Prefix + "/v1/events",
		Summary:     "Stream message events (Server-Sent Events)",
		Description: "Sends `ready` on connect, then events of the inboxes the caller can view. A comment line is sent every 25s as heartbeat. " +
			"Events are not replayed after a reconnect: refetch on `ready`. The server closes the stream if the client falls behind.",
		Tags: []string{"Events"},
	}, map[string]any{
		"ready":                       StreamReady{},
		string(events.MessageCreated): MessageCreatedEvent{},
		string(events.MessageDeleted): MessageDeletedEvent{},
		string(events.MessageRead):    MessageReadEvent{},
		string(events.InboxCleared):   InboxClearedEvent{},
		string(events.InboxChanged):   InboxChangedEvent{},
		string(events.InboxPruned):    InboxPrunedEvent{},
	}, func(ctx context.Context, in *eventsInput, send sse.Sender) {
		// Access is fixed for the life of the stream; an AccessChanged event
		// for this user ends it so the client reconnects with fresh access.
		access := authz.FromContext(ctx)
		userID := auth.FromContext(ctx).User.ID
		filter := func(e events.Event) bool {
			if e.Kind == events.AccessChanged {
				return e.UserID == userID
			}
			return access.Can(e.InboxID, authz.View) && (in.Inbox == "" || e.InboxID == in.Inbox)
		}
		ch := d.Events.Subscribe(ctx, filter)
		if err := send(sse.Message{Data: StreamReady{ServerTime: time.Now().UTC()}, Retry: 2000}); err != nil {
			return
		}
		tick := time.NewTicker(heartbeatInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if send.Comment("heartbeat") != nil {
					return
				}
			case e, ok := <-ch:
				if !ok || e.Kind == events.AccessChanged {
					return
				}
				if v := toSSE(e); v != nil {
					if send.Data(v) != nil {
						return
					}
				}
			}
		}
	})
}
