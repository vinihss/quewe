// Package sqlite implements the outbound repositories on top of an embedded
// SQLite database (modernc.org/sqlite, pure Go, no CGO).
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/vinihss/quewe/services/quewe/internal/adapters/outbound/sqlutil"
)

// DB wraps *sql.DB with the pragmas and single-writer policy used by quewe.
type DB struct {
	*sql.DB
	path string
}

// Open opens (and creates if needed) a SQLite database at path.
//
// WAL allows readers while a writer holds the lock; busy_timeout absorbs short
// contention between processes. MaxOpenConns(1) serializes writes inside this
// process, which is what makes the queue reservation atomic without
// FOR UPDATE SKIP LOCKED.
func Open(path string) (*DB, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("sqlite: empty database path")
	}

	dsn, err := buildDSN(path)
	if err != nil {
		return nil, err
	}

	if path != ":memory:" {
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("sqlite: create data dir: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: ping: %w", err)
	}
	return &DB{DB: db, path: path}, nil
}

func buildDSN(path string) (string, error) {
	pragmas := []string{
		"journal_mode(WAL)",
		"busy_timeout(5000)",
		"foreign_keys(1)",
		"synchronous(NORMAL)",
	}
	if path == ":memory:" {
		var b strings.Builder
		b.WriteString("file:quewe?mode=memory&cache=shared")
		for _, p := range pragmas {
			b.WriteString("&_pragma=")
			b.WriteString(url.QueryEscape(p))
		}
		b.WriteString("&_time_format=sqlite")
		return b.String(), nil
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("sqlite: resolve path: %w", err)
	}
	u := url.URL{Scheme: "file", Path: abs}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	q.Set("_time_format", "sqlite")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// WithinTx runs fn inside a BEGIN IMMEDIATE transaction.
//
// Repositories pick the transaction up through sqlutil.ExecutorFrom, so every
// call made with the returned context participates in the same transaction.
// Nested calls join the outer transaction.
func (d *DB) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if sqlutil.ExecutorFrom(ctx, nil) != nil {
		return fn(ctx)
	}
	conn, err := d.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite: acquire conn: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("sqlite: begin: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if err := fn(sqlutil.WithExecutor(ctx, conn)); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("sqlite: commit: %w", err)
	}
	done = true
	return nil
}

// Close releases the database handle.
func (d *DB) Close() error {
	if d == nil || d.DB == nil {
		return nil
	}
	return d.DB.Close()
}

// Path returns the on-disk path (or ":memory:").
func (d *DB) Path() string { return d.path }

// Transactor adapts DB to the ports/tx.Transactor interface.
type Transactor struct{ db *DB }

func NewTransactor(db *DB) *Transactor { return &Transactor{db: db} }

func (t *Transactor) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return t.db.WithinTx(ctx, fn)
}

func utc(t time.Time) time.Time { return t.UTC() }

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func strOrNull(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

func rawJSON(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

func jsonString(v any) string {
	if v == nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}
