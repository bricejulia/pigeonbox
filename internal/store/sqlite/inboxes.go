package sqlite

import (
	"context"
	"database/sql"
	"time"
	"uuid"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// InboxStore implements store.InboxStore.
type InboxStore struct {
	db *DB
}

var _ store.InboxStore = (*InboxStore)(nil)

// NewInboxStore returns an InboxStore backed by db.
func NewInboxStore(db *DB) *InboxStore { return &InboxStore{db: db} }

const inboxColumns = `id, name, smtp_username, smtp_password_enc, max_messages, ttl_seconds, max_message_bytes, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanInbox(row scanner) (*store.Inbox, error) {
	var (
		in               store.Inbox
		maxMsgs, ttl, mb sql.NullInt64
		created, updated int64
	)
	if err := row.Scan(&in.ID, &in.Name, &in.SMTPUsername, &in.SMTPPasswordEnc, &maxMsgs, &ttl, &mb, &created, &updated); err != nil {
		return nil, mapErr(err)
	}
	if maxMsgs.Valid {
		v := int(maxMsgs.Int64)
		in.Limits.MaxMessages = &v
	}
	if ttl.Valid {
		v := time.Duration(ttl.Int64) * time.Second
		in.Limits.TTL = &v
	}
	if mb.Valid {
		v := mb.Int64
		in.Limits.MaxMessageBytes = &v
	}
	in.CreatedAt, in.UpdatedAt = fromMillis(created), fromMillis(updated)
	return &in, nil
}

func limitArgs(l store.Limits) (maxMsgs, ttl, mb sql.NullInt64) {
	if l.MaxMessages != nil {
		maxMsgs = sql.NullInt64{Int64: int64(*l.MaxMessages), Valid: true}
	}
	if l.TTL != nil {
		ttl = sql.NullInt64{Int64: int64(l.TTL.Seconds()), Valid: true}
	}
	if l.MaxMessageBytes != nil {
		mb = sql.NullInt64{Int64: *l.MaxMessageBytes, Valid: true}
	}
	return maxMsgs, ttl, mb
}

// Create implements store.InboxStore.
func (s *InboxStore) Create(ctx context.Context, in *store.Inbox) error {
	if in.ID == "" {
		in.ID = uuid.NewV7().String()
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = in.CreatedAt
	maxMsgs, ttl, mb := limitArgs(in.Limits)
	_, err := s.db.Write.ExecContext(ctx, `INSERT INTO inboxes (`+inboxColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID, in.Name, in.SMTPUsername, in.SMTPPasswordEnc, maxMsgs, ttl, mb, toMillis(in.CreatedAt), toMillis(in.UpdatedAt))
	return mapErr(err)
}

// Get implements store.InboxStore.
func (s *InboxStore) Get(ctx context.Context, id string) (*store.Inbox, error) {
	return scanInbox(s.db.Read.QueryRowContext(ctx, `SELECT `+inboxColumns+` FROM inboxes WHERE id = ?`, id))
}

// GetBySMTPUsername implements store.InboxStore.
func (s *InboxStore) GetBySMTPUsername(ctx context.Context, username string) (*store.Inbox, error) {
	return scanInbox(s.db.Read.QueryRowContext(ctx, `SELECT `+inboxColumns+` FROM inboxes WHERE smtp_username = ?`, username))
}

// List implements store.InboxStore.
func (s *InboxStore) List(ctx context.Context) ([]store.Inbox, error) {
	rows, err := s.db.Read.QueryContext(ctx, `SELECT `+inboxColumns+` FROM inboxes ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.Inbox
	for rows.Next() {
		in, err := scanInbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *in)
	}
	return out, rows.Err()
}

// Update implements store.InboxStore.
func (s *InboxStore) Update(ctx context.Context, in *store.Inbox) error {
	in.UpdatedAt = time.Now().UTC().Truncate(time.Millisecond)
	maxMsgs, ttl, mb := limitArgs(in.Limits)
	res, err := s.db.Write.ExecContext(ctx, `UPDATE inboxes SET name = ?, smtp_username = ?, smtp_password_enc = ?,
		max_messages = ?, ttl_seconds = ?, max_message_bytes = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.SMTPUsername, in.SMTPPasswordEnc, maxMsgs, ttl, mb, toMillis(in.UpdatedAt), in.ID)
	if err != nil {
		return mapErr(err)
	}
	return requireOne(res)
}

// Delete implements store.InboxStore.
func (s *InboxStore) Delete(ctx context.Context, id string) ([]string, error) {
	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	keys, err := queryStrings(ctx, tx, `SELECT blob_key FROM messages WHERE inbox_id = ?`, id)
	if err != nil {
		return nil, err
	}
	// Tokens scoped to this inbox only would lose their last scope row by
	// cascade and silently cover every inbox: delete them instead.
	if _, err := tx.ExecContext(ctx, `DELETE FROM api_tokens WHERE id IN (
			SELECT token_id FROM api_token_inboxes WHERE inbox_id = ?
		) AND id NOT IN (
			SELECT token_id FROM api_token_inboxes WHERE inbox_id <> ?
		)`, id, id); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM inboxes WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	if err := requireOne(res); err != nil {
		return nil, err
	}
	return keys, tx.Commit()
}

func requireOne(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func queryStrings(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
