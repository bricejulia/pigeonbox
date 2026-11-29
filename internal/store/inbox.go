package store

import (
	"context"
	"time"
)

// Limits are per-inbox overrides. A nil field means "use the global default".
type Limits struct {
	MaxMessages     *int
	TTL             *time.Duration
	MaxMessageBytes *int64
}

// Inbox is a mailbox that catches mail sent with its SMTP credentials.
type Inbox struct {
	ID           string
	Name         string
	SMTPUsername string
	// SMTPPasswordEnc is the SMTP password encrypted with the server key.
	SMTPPasswordEnc []byte
	Limits          Limits
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// InboxStore persists inboxes. Access filtering is the caller's concern.
type InboxStore interface {
	// Create inserts in. ID and timestamps are set when empty.
	Create(ctx context.Context, in *Inbox) error
	Get(ctx context.Context, id string) (*Inbox, error)
	GetBySMTPUsername(ctx context.Context, username string) (*Inbox, error)
	// List returns all inboxes ordered by name.
	List(ctx context.Context) ([]Inbox, error)
	// Update saves name, credentials and limits; it sets UpdatedAt.
	Update(ctx context.Context, in *Inbox) error
	// Delete removes the inbox and, by cascade, its messages. It returns
	// the blob keys of the deleted messages for BlobStore cleanup.
	Delete(ctx context.Context, id string) (blobKeys []string, err error)
}
