package sqlite

import (
	"context"
	"database/sql"
	"time"
	"uuid"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// TokenStore implements store.TokenStore.
type TokenStore struct {
	db *DB
}

var _ store.TokenStore = (*TokenStore)(nil)

// NewTokenStore returns a TokenStore backed by db.
func NewTokenStore(db *DB) *TokenStore { return &TokenStore{db: db} }

const tokenColumns = //nolint:gosec // G101: column names, not a credential
`id, user_id, name, read_only, created_at, last_used_at, expires_at`

func scanToken(row scanner) (*store.APIToken, error) {
	var (
		t                store.APIToken
		readOnly         int
		created          int64
		lastUsed, expiry sql.NullInt64
	)
	if err := row.Scan(&t.ID, &t.UserID, &t.Name, &readOnly, &created, &lastUsed, &expiry); err != nil {
		return nil, mapErr(err)
	}
	t.ReadOnly = readOnly == 1
	t.CreatedAt, t.LastUsedAt, t.ExpiresAt = fromMillis(created), ptrMillis(lastUsed), ptrMillis(expiry)
	return &t, nil
}

func (s *TokenStore) loadInboxes(ctx context.Context, ts ...*store.APIToken) error {
	for _, t := range ts {
		ids, err := queryStrings(ctx, s.db.Read, `SELECT inbox_id FROM api_token_inboxes WHERE token_id = ? ORDER BY inbox_id`, t.ID)
		if err != nil {
			return err
		}
		t.InboxIDs = ids
	}
	return nil
}

// Create implements store.TokenStore.
func (s *TokenStore) Create(ctx context.Context, t *store.APIToken, hash []byte) error {
	if t.ID == "" {
		t.ID = uuid.NewV7().String()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)
	}
	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO api_tokens (id, user_id, name, token_hash, read_only, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, hash, boolInt(t.ReadOnly), toMillis(t.CreatedAt), nullMillis(t.ExpiresAt)); err != nil {
		return mapErr(err)
	}
	for _, in := range t.InboxIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO api_token_inboxes (token_id, inbox_id) VALUES (?, ?)`, t.ID, in); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit()
}

// GetByHash implements store.TokenStore.
func (s *TokenStore) GetByHash(ctx context.Context, hash []byte) (*store.APIToken, error) {
	t, err := scanToken(s.db.Read.QueryRowContext(ctx, `SELECT `+tokenColumns+` FROM api_tokens WHERE token_hash = ?`, hash))
	if err != nil {
		return nil, err
	}
	return t, s.loadInboxes(ctx, t)
}

// ListForUser implements store.TokenStore.
func (s *TokenStore) ListForUser(ctx context.Context, userID string) ([]store.APIToken, error) {
	rows, err := s.db.Read.QueryContext(ctx, `SELECT `+tokenColumns+` FROM api_tokens WHERE user_id = ? ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []store.APIToken{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.loadInboxes(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Delete implements store.TokenStore.
func (s *TokenStore) Delete(ctx context.Context, userID, id string) error {
	res, err := s.db.Write.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	return requireOne(res)
}

// DeleteForUser implements store.TokenStore.
func (s *TokenStore) DeleteForUser(ctx context.Context, userID string) error {
	_, err := s.db.Write.ExecContext(ctx, `DELETE FROM api_tokens WHERE user_id = ?`, userID)
	return err
}

// Touch implements store.TokenStore.
func (s *TokenStore) Touch(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.Write.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, toMillis(at), id)
	return err
}
