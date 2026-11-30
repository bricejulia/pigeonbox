// Package sqlite opens the pigeonbox SQLite database and applies migrations.
//
// SQLite allows one writer at a time, so the database is opened twice: a
// single-connection pool for writes (transactions start IMMEDIATE, avoiding
// lock upgrade deadlocks) and a multi-connection read-only pool.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"modernc.org/sqlite" // also registers the "sqlite" driver
)

func init() {
	// Reject multi-statement _pragma values in DSNs.
	sqlite.StrictPragmas(true)
}

// FileName is the database file inside the data directory.
const FileName = "pigeonbox.db"

// DB holds the write and read connection pools of one database file.
type DB struct {
	// Write has a single connection; use it for every statement that writes.
	Write *sql.DB
	// Read is read-only (PRAGMA query_only) and safe for concurrent queries.
	Read *sql.DB
	path string
}

var basePragmas = []string{
	"journal_mode(WAL)",
	"busy_timeout(5000)",
	"foreign_keys(1)",
	"synchronous(NORMAL)",
}

// Open opens (creating if needed) the database in dataDir and applies all
// pending migrations.
func Open(ctx context.Context, dataDir string) (*DB, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return OpenFile(ctx, filepath.Join(dataDir, FileName))
}

// OpenFile is Open with an explicit database file path.
func OpenFile(ctx context.Context, path string) (*DB, error) {
	if strings.ContainsAny(path, "?#") {
		return nil, fmt.Errorf("database path must not contain '?' or '#': %q", path)
	}
	write, err := sql.Open("sqlite", dsn(path, "_txlock=immediate"))
	if err != nil {
		return nil, err
	}
	write.SetMaxOpenConns(1)

	// Migrate before opening the read pool so WAL mode is already set.
	if err := Migrate(ctx, write); err != nil {
		_ = write.Close()
		return nil, err
	}

	read, err := sql.Open("sqlite", dsn(path, "_pragma=query_only(1)"))
	if err != nil {
		_ = write.Close()
		return nil, err
	}
	read.SetMaxOpenConns(max(4, runtime.NumCPU()))

	db := &DB{Write: write, Read: read, path: path}
	if err := db.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// Ping checks both pools. It is used as the readiness check.
func (db *DB) Ping(ctx context.Context) error {
	return errors.Join(db.Write.PingContext(ctx), db.Read.PingContext(ctx))
}

// Close closes both pools.
func (db *DB) Close() error {
	return errors.Join(db.Read.Close(), db.Write.Close())
}

func dsn(path string, extra ...string) string {
	q := url.Values{}
	for _, p := range basePragmas {
		q.Add("_pragma", p)
	}
	s := "file:" + path + "?" + q.Encode()
	for _, e := range extra {
		s += "&" + e
	}
	return s
}

// Size returns the bytes used on disk by the database file and its WAL.
func (db *DB) Size(ctx context.Context) (int64, error) {
	var n int64
	if err := db.Read.QueryRowContext(ctx,
		`SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&n); err != nil {
		return 0, err
	}
	if fi, err := os.Stat(db.path + "-wal"); err == nil {
		n += fi.Size()
	}
	return n, nil
}
