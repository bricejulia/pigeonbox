package sqlite

import (
	"context"
	"database/sql"
	"time"
	"uuid"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// UserStore implements store.UserStore.
type UserStore struct {
	db *DB
}

var _ store.UserStore = (*UserStore)(nil)

// NewUserStore returns a UserStore backed by db.
func NewUserStore(db *DB) *UserStore { return &UserStore{db: db} }

const userColumns = `id, email, name, role, active, oidc_issuer, oidc_subject, created_at, last_login_at`

func scanUser(row scanner) (*store.User, error) {
	var (
		u               store.User
		active          int
		issuer, subject sql.NullString
		created         int64
		lastLogin       sql.NullInt64
	)
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &active, &issuer, &subject, &created, &lastLogin); err != nil {
		return nil, mapErr(err)
	}
	u.Active = active == 1
	u.OIDCIssuer, u.OIDCSubject = issuer.String, subject.String
	u.CreatedAt = fromMillis(created)
	u.LastLoginAt = ptrMillis(lastLogin)
	return &u, nil
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// Create implements store.UserStore.
func (s *UserStore) Create(ctx context.Context, u *store.User) error {
	if u.ID == "" {
		u.ID = uuid.NewV7().String()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)
	}
	if u.Role == "" {
		u.Role = store.RoleMember
	}
	_, err := s.db.Write.ExecContext(ctx, `INSERT INTO users (`+userColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.Name, u.Role, boolInt(u.Active), nullString(u.OIDCIssuer), nullString(u.OIDCSubject),
		toMillis(u.CreatedAt), nullMillis(u.LastLoginAt))
	return mapErr(err)
}

// Get implements store.UserStore.
func (s *UserStore) Get(ctx context.Context, id string) (*store.User, error) {
	return scanUser(s.db.Read.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// GetByEmail implements store.UserStore.
func (s *UserStore) GetByEmail(ctx context.Context, email string) (*store.User, error) {
	return scanUser(s.db.Read.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, email))
}

// GetByOIDC implements store.UserStore.
func (s *UserStore) GetByOIDC(ctx context.Context, issuer, subject string) (*store.User, error) {
	return scanUser(s.db.Read.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE oidc_issuer = ? AND oidc_subject = ?`, issuer, subject))
}

// List implements store.UserStore.
func (s *UserStore) List(ctx context.Context) ([]store.User, error) {
	rows, err := s.db.Read.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []store.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// Update implements store.UserStore.
func (s *UserStore) Update(ctx context.Context, u *store.User) error {
	res, err := s.db.Write.ExecContext(ctx, `UPDATE users SET email = ?, name = ?, role = ?, active = ? WHERE id = ?`,
		u.Email, u.Name, u.Role, boolInt(u.Active), u.ID)
	if err != nil {
		return mapErr(err)
	}
	return requireOne(res)
}

// RecordLogin implements store.UserStore.
func (s *UserStore) RecordLogin(ctx context.Context, id, issuer, subject, name string, at time.Time) error {
	res, err := s.db.Write.ExecContext(ctx, `UPDATE users
		SET oidc_issuer = ?, oidc_subject = ?, last_login_at = ?,
		    name = CASE WHEN ? <> '' THEN ? ELSE name END
		WHERE id = ? AND (oidc_subject IS NULL OR (oidc_issuer = ? AND oidc_subject = ?))`,
		issuer, subject, toMillis(at), name, name, id, issuer, subject)
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return store.ErrConflict
}

// Delete implements store.UserStore.
func (s *UserStore) Delete(ctx context.Context, id string) error {
	res, err := s.db.Write.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return requireOne(res)
}
