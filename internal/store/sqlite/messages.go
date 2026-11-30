package sqlite

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/bricejulia/pigeonbox/internal/store"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

// MessageStore implements store.MessageStore.
type MessageStore struct {
	db *DB
}

var _ store.MessageStore = (*MessageStore)(nil)

// NewMessageStore returns a MessageStore backed by db.
func NewMessageStore(db *DB) *MessageStore { return &MessageStore{db: db} }

const messageColumns = `id, inbox_id, blob_key, message_id, subject, from_json, to_json, cc_json, bcc_json,
	envelope_from, envelope_rcpt, size, has_attachments, is_read, sent_at, received_at`

// Insert implements store.MessageStore.
func (s *MessageStore) Insert(ctx context.Context, m *store.Message) error {
	if m.ID == "" {
		m.ID = uuid.NewV7().String()
	}
	if m.ReceivedAt.IsZero() {
		m.ReceivedAt = time.Now().UTC().Truncate(time.Millisecond)
	}
	for _, a := range m.Attachments {
		m.HasAttachments = m.HasAttachments || !a.Inline
	}

	jsons := make([]string, 5)
	for i, v := range []any{m.From, m.To, m.Cc, m.Bcc, m.EnvelopeRcpt} {
		b, err := json.Marshal(nonNil(v))
		if err != nil {
			return err
		}
		jsons[i] = string(b)
	}

	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `INSERT INTO messages (`+messageColumns+`, search_text)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.InboxID, m.BlobKey, m.MessageID, m.Subject, jsons[0], jsons[1], jsons[2], jsons[3],
		m.EnvelopeFrom, jsons[4], m.Size, boolInt(m.HasAttachments), boolInt(m.IsRead),
		nullMillis(m.SentAt), toMillis(m.ReceivedAt), searchText(m))
	if err != nil {
		return mapErr(err)
	}

	for i := range m.Attachments {
		a := &m.Attachments[i]
		if a.ID == "" {
			a.ID = uuid.NewV7().String()
		}
		if a.ContentType == "" {
			a.ContentType = "application/octet-stream"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO attachments
			(id, message_id, part_index, filename, content_type, content_id, inline, size)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, m.ID, a.PartIndex, a.Filename, a.ContentType, a.ContentID, boolInt(a.Inline), a.Size); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit()
}

// searchText is what substring search matches: subject, from, to and cc.
func searchText(m *store.Message) string {
	var b strings.Builder
	b.WriteString(m.Subject)
	for _, list := range [][]store.Address{m.From, m.To, m.Cc} {
		for _, a := range list {
			b.WriteString("\n" + a.Name + " <" + a.Address + ">")
		}
	}
	return strings.ToLower(b.String())
}

func nonNil(v any) any {
	switch x := v.(type) {
	case []store.Address:
		if x == nil {
			return []store.Address{}
		}
	case []string:
		if x == nil {
			return []string{}
		}
	}
	return v
}

func scanMessage(row scanner) (*store.Message, error) {
	var (
		m                 store.Message
		from, to, cc, bcc string
		rcpt              string
		hasAtt, isRead    int
		sentAt            sql.NullInt64
		receivedAt        int64
	)
	if err := row.Scan(&m.ID, &m.InboxID, &m.BlobKey, &m.MessageID, &m.Subject, &from, &to, &cc, &bcc,
		&m.EnvelopeFrom, &rcpt, &m.Size, &hasAtt, &isRead, &sentAt, &receivedAt); err != nil {
		return nil, mapErr(err)
	}
	for _, f := range []struct {
		src string
		dst any
	}{{from, &m.From}, {to, &m.To}, {cc, &m.Cc}, {bcc, &m.Bcc}, {rcpt, &m.EnvelopeRcpt}} {
		if err := json.Unmarshal([]byte(f.src), f.dst); err != nil {
			return nil, fmt.Errorf("decode message %s: %w", m.ID, err)
		}
	}
	m.HasAttachments, m.IsRead = hasAtt == 1, isRead == 1
	m.SentAt, m.ReceivedAt = ptrMillis(sentAt), fromMillis(receivedAt)
	return &m, nil
}

// Get implements store.MessageStore.
func (s *MessageStore) Get(ctx context.Context, id string) (*store.Message, error) {
	m, err := scanMessage(s.db.Read.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Read.QueryContext(ctx, `SELECT id, part_index, filename, content_type, content_id, inline, size
		FROM attachments WHERE message_id = ? ORDER BY part_index`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			a      store.Attachment
			inline int
		)
		if err := rows.Scan(&a.ID, &a.PartIndex, &a.Filename, &a.ContentType, &a.ContentID, &inline, &a.Size); err != nil {
			return nil, err
		}
		a.Inline = inline == 1
		m.Attachments = append(m.Attachments, a)
	}
	return m, rows.Err()
}

// List implements store.MessageStore.
func (s *MessageStore) List(ctx context.Context, q store.ListQuery) (*store.MessagePage, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	limit = min(limit, maxPageSize)

	where := []string{"inbox_id = ?"}
	args := []any{q.InboxID}
	if term := strings.TrimSpace(q.Search); term != "" {
		where = append(where, "instr(search_text, ?) > 0")
		args = append(args, strings.ToLower(term))
	}
	if q.HasAttachments != nil {
		where = append(where, "has_attachments = ?")
		args = append(args, boolInt(*q.HasAttachments))
	}
	if q.Cursor != "" {
		ms, id, err := decodeCursor(q.Cursor)
		if err != nil {
			return nil, err
		}
		where = append(where, "(received_at < ? OR (received_at = ? AND id < ?))")
		args = append(args, ms, ms, id)
	}
	args = append(args, limit+1)

	rows, err := s.db.Read.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE `+ //nolint:gosec // where holds fixed clauses only
		strings.Join(where, " AND ")+` ORDER BY received_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	page := &store.MessagePage{Messages: []store.Message{}}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		page.Messages = append(page.Messages, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Messages) > limit {
		page.Messages = page.Messages[:limit]
		last := page.Messages[limit-1]
		page.NextCursor = encodeCursor(toMillis(last.ReceivedAt), last.ID)
	}
	return page, nil
}

func encodeCursor(ms int64, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(ms, 10) + ":" + id))
}

func decodeCursor(c string) (int64, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err == nil {
		if msStr, id, ok := strings.Cut(string(b), ":"); ok && id != "" {
			if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil {
				return ms, id, nil
			}
		}
	}
	return 0, "", fmt.Errorf("%w: invalid cursor", store.ErrInvalid)
}

// SetRead implements store.MessageStore.
func (s *MessageStore) SetRead(ctx context.Context, id string, read bool) error {
	res, err := s.db.Write.ExecContext(ctx, `UPDATE messages SET is_read = ? WHERE id = ?`, boolInt(read), id)
	if err != nil {
		return err
	}
	return requireOne(res)
}

// Delete implements store.MessageStore.
func (s *MessageStore) Delete(ctx context.Context, ids ...string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	in, args := inList(ids)
	return s.deleteWhere(ctx, "id IN "+in, args...)
}

// DeleteAll implements store.MessageStore.
func (s *MessageStore) DeleteAll(ctx context.Context, inboxID string) ([]string, error) {
	return s.deleteWhere(ctx, "inbox_id = ?", inboxID)
}

func (s *MessageStore) deleteWhere(ctx context.Context, where string, args ...any) ([]string, error) {
	rows, err := s.db.Write.QueryContext(ctx, `DELETE FROM messages WHERE `+where+` RETURNING blob_key`, args...) //nolint:gosec // where is built from fixed clauses
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// UnreadCounts implements store.MessageStore.
func (s *MessageStore) UnreadCounts(ctx context.Context, inboxIDs ...string) (map[string]int, error) {
	counts := make(map[string]int, len(inboxIDs))
	if len(inboxIDs) == 0 {
		return counts, nil
	}
	in, args := inList(inboxIDs)
	query := `SELECT inbox_id, count(*) FROM messages WHERE is_read = 0 AND inbox_id IN ` + in + ` GROUP BY inbox_id` //nolint:gosec // inList only emits placeholders
	rows, err := s.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for _, id := range inboxIDs {
		counts[id] = 0
	}
	for rows.Next() {
		var (
			id string
			n  int
		)
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// Prune implements store.MessageStore. Both rules run in one statement, so a
// concurrent insert cannot be pruned by a stale count.
func (s *MessageStore) Prune(ctx context.Context, inboxID string, keep int, olderThan time.Time) ([]store.Deleted, error) {
	if keep <= 0 && olderThan.IsZero() {
		return nil, nil
	}
	var (
		clauses []string
		args    = []any{inboxID}
	)
	if !olderThan.IsZero() {
		clauses = append(clauses, "received_at < ?")
		args = append(args, toMillis(olderThan))
	}
	if keep > 0 {
		clauses = append(clauses, `id IN (SELECT id FROM messages WHERE inbox_id = ?
			ORDER BY received_at DESC, id DESC LIMIT -1 OFFSET ?)`)
		args = append(args, inboxID, keep)
	}
	query := `DELETE FROM messages WHERE inbox_id = ? AND (` + strings.Join(clauses, " OR ") + `) RETURNING id, blob_key` //nolint:gosec // fixed clauses
	rows, err := s.db.Write.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.Deleted
	for rows.Next() {
		var d store.Deleted
		if err := rows.Scan(&d.ID, &d.BlobKey); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
