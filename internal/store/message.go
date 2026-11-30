package store

import (
	"context"
	"time"
)

// Address is a parsed email address.
type Address struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

// Attachment is metadata about a MIME part; content is read from the raw source.
type Attachment struct {
	ID          string
	PartIndex   int
	Filename    string
	ContentType string
	ContentID   string
	Inline      bool
	Size        int64
}

// Message is a caught email. The raw source lives in the BlobStore under BlobKey.
type Message struct {
	ID             string
	InboxID        string
	BlobKey        string
	MessageID      string // Message-ID header
	Subject        string
	From           []Address
	To             []Address
	Cc             []Address
	Bcc            []Address
	EnvelopeFrom   string
	EnvelopeRcpt   []string
	Size           int64
	HasAttachments bool
	IsRead         bool
	SentAt         *time.Time // Date header, if parseable
	ReceivedAt     time.Time
	// Attachments is filled by Get, not by List.
	Attachments []Attachment
}

// ListQuery selects messages of one inbox, newest first.
type ListQuery struct {
	InboxID string
	// Search is a case-insensitive substring of subject, from, to or cc.
	Search         string
	HasAttachments *bool
	// Limit defaults to 50 and is capped at 200.
	Limit int
	// Cursor is the NextCursor of a previous page.
	Cursor string
}

// MessagePage is one page of List results.
type MessagePage struct {
	Messages []Message
	// NextCursor is empty on the last page.
	NextCursor string
}

// Deleted identifies a deleted message.
type Deleted struct {
	ID      string
	BlobKey string
}

// MessageStore persists message metadata.
type MessageStore interface {
	// Insert stores m and its attachments. ID, attachment IDs and
	// ReceivedAt are set when empty. HasAttachments is set when any
	// attachment is not inline.
	Insert(ctx context.Context, m *Message) error
	// Get returns a message with its attachments.
	Get(ctx context.Context, id string) (*Message, error)
	List(ctx context.Context, q ListQuery) (*MessagePage, error)
	SetRead(ctx context.Context, id string, read bool) error
	// Delete removes messages and returns their blob keys.
	Delete(ctx context.Context, ids ...string) (blobKeys []string, err error)
	// DeleteAll removes every message of an inbox and returns their blob keys.
	DeleteAll(ctx context.Context, inboxID string) (blobKeys []string, err error)
	// Prune deletes the messages of an inbox received before olderThan (zero
	// time: none) and those beyond the newest keep (0: no count limit). It
	// returns what was deleted, for blob cleanup and events.
	Prune(ctx context.Context, inboxID string, keep int, olderThan time.Time) ([]Deleted, error)
	// UnreadCounts returns unread message counts keyed by inbox ID.
	UnreadCounts(ctx context.Context, inboxIDs ...string) (map[string]int, error)
}
