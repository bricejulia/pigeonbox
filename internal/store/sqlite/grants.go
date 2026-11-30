package sqlite

import (
	"context"
	"time"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// GrantStore implements store.GrantStore.
type GrantStore struct {
	db *DB
}

var _ store.GrantStore = (*GrantStore)(nil)

// NewGrantStore returns a GrantStore backed by db.
func NewGrantStore(db *DB) *GrantStore { return &GrantStore{db: db} }

// Set implements store.GrantStore.
func (s *GrantStore) Set(ctx context.Context, g *store.Grant) error {
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)
	}
	_, err := s.db.Write.ExecContext(ctx, `INSERT INTO inbox_grants (inbox_id, user_id, role, granted_by, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (inbox_id, user_id) DO UPDATE SET role = excluded.role, granted_by = excluded.granted_by`,
		g.InboxID, g.UserID, g.Role, nullString(g.GrantedBy), toMillis(g.CreatedAt))
	return mapErr(err)
}

// Delete implements store.GrantStore.
func (s *GrantStore) Delete(ctx context.Context, inboxID, userID string) error {
	res, err := s.db.Write.ExecContext(ctx, `DELETE FROM inbox_grants WHERE inbox_id = ? AND user_id = ?`, inboxID, userID)
	if err != nil {
		return err
	}
	return requireOne(res)
}

// ForUser implements store.GrantStore.
func (s *GrantStore) ForUser(ctx context.Context, userID string) (map[string]store.InboxRole, error) {
	rows, err := s.db.Read.QueryContext(ctx, `SELECT inbox_id, role FROM inbox_grants WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]store.InboxRole{}
	for rows.Next() {
		var (
			id   string
			role store.InboxRole
		)
		if err := rows.Scan(&id, &role); err != nil {
			return nil, err
		}
		out[id] = role
	}
	return out, rows.Err()
}

// Members implements store.GrantStore.
func (s *GrantStore) Members(ctx context.Context, inboxID string) ([]store.Member, error) {
	rows, err := s.db.Read.QueryContext(ctx, `SELECT g.inbox_id, g.user_id, g.role, COALESCE(g.granted_by, ''), g.created_at,
			u.email, u.name, u.active
		FROM inbox_grants g JOIN users u ON u.id = g.user_id
		WHERE g.inbox_id = ? ORDER BY u.email`, inboxID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []store.Member{}
	for rows.Next() {
		var (
			m       store.Member
			created int64
			active  int
		)
		if err := rows.Scan(&m.InboxID, &m.UserID, &m.Role, &m.GrantedBy, &created, &m.Email, &m.Name, &active); err != nil {
			return nil, err
		}
		m.CreatedAt, m.Active = fromMillis(created), active == 1
		out = append(out, m)
	}
	return out, rows.Err()
}
