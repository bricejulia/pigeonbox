package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bricejulia/pigeonbox/internal/events"
	"github.com/bricejulia/pigeonbox/internal/store"
)

type sseEvent struct {
	name, data string
}

// readSSE parses events (and heartbeat comments, as name ":") from body.
func readSSE(ctx context.Context, t *testing.T, url string) <-chan sseEvent {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	res, err := http.DefaultClient.Do(req) //nolint:bodyclose // closed by the reader goroutine
	if err != nil {
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	out := make(chan sseEvent, 32)
	go func() {
		defer close(out)
		defer func() { _ = res.Body.Close() }()
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, ":"):
				out <- sseEvent{name: ":"}
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.data = strings.TrimPrefix(line, "data: ")
			case line == "" && ev.data != "":
				if ev.name == "" {
					ev.name = "message"
				}
				out <- ev
				ev = sseEvent{}
			}
		}
	}()
	return out
}

func next(t *testing.T, ch <-chan sseEvent, skipHeartbeats bool) sseEvent {
	t.Helper()
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("stream closed")
			}
			if skipHeartbeats && ev.name == ":" {
				continue
			}
			return ev
		case <-time.After(2 * time.Second):
			t.Fatal("timeout waiting for event")
		}
	}
}

func TestEventStream(t *testing.T) {
	e := newEnv(t)
	srv := httptest.NewServer(e.handler)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	other := &store.Inbox{Name: "Other", SMTPUsername: "u2", SMTPPasswordEnc: []byte{1}}
	if err := e.deps.Inboxes.Create(ctx, other); err != nil {
		t.Fatal(err)
	}

	stream := readSSE(ctx, t, srv.URL+"/api/v1/events?inbox="+e.inbox.ID)
	if ev := next(t, stream, true); ev.name != "ready" {
		t.Fatalf("first event %+v", ev)
	}

	// Event for another inbox must be filtered out.
	e.deps.Events.Publish(events.Event{
		Kind: events.MessageCreated, InboxID: other.ID, MessageID: "x",
		Message: &store.Message{ID: "x", InboxID: other.ID},
	})

	m := e.deliver(readFixture(t, "plain.eml"))
	e.deps.Events.Publish(events.Event{Kind: events.MessageCreated, InboxID: m.InboxID, MessageID: m.ID, Message: m})
	ev := next(t, stream, true)
	var created MessageCreatedEvent
	if ev.name != "message.created" || json.Unmarshal([]byte(ev.data), &created) != nil || created.Message.ID != m.ID {
		t.Fatalf("created: %+v", ev)
	}

	e.getJSON("/api/v1/messages/"+m.ID, http.StatusOK, nil) // marks read
	ev = next(t, stream, true)
	var read MessageReadEvent
	if ev.name != "message.read" || json.Unmarshal([]byte(ev.data), &read) != nil || !read.IsRead || read.ID != m.ID {
		t.Fatalf("read: %+v", ev)
	}

	e.send(http.MethodPut, "/api/v1/messages/"+m.ID+"/read", `{"isRead":false}`)
	if ev := next(t, stream, true); ev.name != "message.read" || !strings.Contains(ev.data, `"isRead":false`) {
		t.Fatalf("unread: %+v", ev)
	}

	e.do(http.MethodDelete, "/api/v1/messages/"+m.ID)
	if ev := next(t, stream, true); ev.name != "message.deleted" || !strings.Contains(ev.data, m.ID) {
		t.Fatalf("deleted: %+v", ev)
	}

	e.do(http.MethodDelete, "/api/v1/inboxes/"+e.inbox.ID+"/messages")
	if ev := next(t, stream, true); ev.name != "inbox.cleared" || !strings.Contains(ev.data, e.inbox.ID) {
		t.Fatalf("cleared: %+v", ev)
	}

	// Closing the bus (server shutdown) ends the stream.
	e.deps.Events.Close()
	for ev := range stream {
		if ev.name != ":" {
			t.Fatalf("unexpected event after close: %+v", ev)
		}
	}
}

func TestEventStreamHeartbeat(t *testing.T) {
	old := heartbeatInterval
	heartbeatInterval = 20 * time.Millisecond
	t.Cleanup(func() { heartbeatInterval = old })

	e := newEnv(t)
	srv := httptest.NewServer(e.handler)
	t.Cleanup(srv.Close)
	stream := readSSE(t.Context(), t, srv.URL+"/api/v1/events")
	if ev := next(t, stream, false); ev.name != "ready" {
		t.Fatalf("first: %+v", ev)
	}
	if ev := next(t, stream, false); ev.name != ":" {
		t.Fatalf("expected heartbeat, got %+v", ev)
	}
}
