package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func openTest(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenSetsPragmas(t *testing.T) {
	db := openTest(t)
	ctx := context.Background()

	var mode string
	if err := db.Write.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	var fk int
	if err := db.Read.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatal("foreign_keys not enabled on read pool")
	}
}

func TestReadPoolIsReadOnly(t *testing.T) {
	db := openTest(t)
	_, err := db.Read.ExecContext(context.Background(), "INSERT INTO settings (key, value) VALUES ('k', 'v')")
	if err == nil {
		t.Fatal("write through read pool should fail")
	}
}

func TestSchemaApplied(t *testing.T) {
	db := openTest(t)
	for _, table := range []string{"users", "sessions", "inboxes", "inbox_grants", "api_tokens", "api_token_inboxes", "messages", "attachments", "blobs", "settings"} {
		var n int
		err := db.Read.QueryRowContext(context.Background(),
			"SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?", table).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing (err=%v)", table, err)
		}
	}
}

func TestForeignKeyCascade(t *testing.T) {
	db := openTest(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Write.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO inboxes (id, name, smtp_username, smtp_password_enc, created_at, updated_at) VALUES ('i1', 'a', 'u', x'00', 0, 0)`)
	exec(`INSERT INTO messages (id, inbox_id, blob_key, size, received_at) VALUES ('m1', 'i1', 'b1', 1, 0)`)
	exec(`DELETE FROM inboxes WHERE id = 'i1'`)

	var n int
	if err := db.Read.QueryRowContext(ctx, "SELECT count(*) FROM messages").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("messages not cascaded on inbox delete")
	}
}

func TestReopenIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		db, err := Open(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
	}
}

func TestRejectsUnsafePath(t *testing.T) {
	_, err := OpenFile(context.Background(), filepath.Join(t.TempDir(), "x.db?mode=memory"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "m.db")))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func version(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMigrateOrderAndIdempotence(t *testing.T) {
	db := rawDB(t)
	ctx := context.Background()
	fsys := fstest.MapFS{
		"0002_b.sql": {Data: []byte("CREATE TABLE b (id INTEGER REFERENCES a (id));")},
		"0001_a.sql": {Data: []byte("CREATE TABLE a (id INTEGER PRIMARY KEY);")},
	}
	if err := migrate(ctx, db, fsys); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fsys); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if v := version(t, db); v != 2 {
		t.Fatalf("version %d, want 2", v)
	}
}

func TestMigrateFailureRollsBack(t *testing.T) {
	db := rawDB(t)
	err := migrate(context.Background(), db, fstest.MapFS{
		"0001_ok.sql":  {Data: []byte("CREATE TABLE ok (id INTEGER);")},
		"0002_bad.sql": {Data: []byte("CREATE TABLE half (id INTEGER); SELEC nonsense;")},
	})
	if err == nil || !strings.Contains(err.Error(), "0002_bad") {
		t.Fatalf("expected error naming 0002_bad, got %v", err)
	}
	if v := version(t, db); v != 1 {
		t.Fatalf("version %d, want 1", v)
	}
	var n int
	_ = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name = 'half'").Scan(&n)
	if n != 0 {
		t.Fatal("partial migration not rolled back")
	}
}

func TestMigrateRejectsNewerDatabase(t *testing.T) {
	db := rawDB(t)
	ctx := context.Background()
	two := fstest.MapFS{
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		"0002_b.sql": {Data: []byte("SELECT 1;")},
	}
	if err := migrate(ctx, db, two); err != nil {
		t.Fatal(err)
	}
	err := migrate(ctx, db, fstest.MapFS{"0001_a.sql": two["0001_a.sql"]})
	if err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("expected newer-schema error, got %v", err)
	}
}

func TestMigrateRejectsBadNames(t *testing.T) {
	for _, name := range []string{"init.sql", "0000_zero.sql", "abc_x.sql"} {
		if err := migrate(context.Background(), rawDB(t), fstest.MapFS{name: {Data: []byte("SELECT 1;")}}); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

// TestPendingUsersMigrationKeepsChildren checks that rebuilding users in 0002
// does not cascade-delete sessions or grants.
func TestPendingUsersMigrationKeepsChildren(t *testing.T) {
	ctx := context.Background()
	db := rawDB(t)
	init, err := migrationsFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fstest.MapFS{"0001_init.sql": {Data: init}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, oidc_issuer, oidc_subject, email, created_at) VALUES ('u1', 'iss', 'sub', 'a@x.test', 1)`,
		`INSERT INTO sessions (id, user_id, created_at, last_seen_at, expires_at) VALUES (x'01', 'u1', 1, 1, 2)`,
		`INSERT INTO inboxes (id, name, smtp_username, smtp_password_enc, created_at, updated_at) VALUES ('i1', 'I', 'su', x'00', 1, 1)`,
		`INSERT INTO inbox_grants (inbox_id, user_id, role, created_at) VALUES ('i1', 'u1', 'viewer', 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM sessions) + (SELECT count(*) FROM inbox_grants)`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("children lost: %d %v", n, err)
	}
	// Pending users (no OIDC identity) are now allowed, several at once.
	for _, id := range []string{"u2", "u3"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO users (id, email, created_at) VALUES (?, ?, 1)`, id, id+"@x.test"); err != nil {
			t.Fatal(err)
		}
	}
	// Foreign keys are enforced again after the migration.
	if _, err := db.ExecContext(ctx, `INSERT INTO sessions (id, user_id, created_at, last_seen_at, expires_at) VALUES (x'02', 'nope', 1, 1, 2)`); err == nil {
		t.Fatal("foreign keys not re-enabled")
	}
}
