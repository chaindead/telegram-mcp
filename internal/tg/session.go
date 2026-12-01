package tg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// IsSQLitePath reports whether the session path points to a SQLite database.
func IsSQLitePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".db", ".sqlite", ".sqlite3":
		return true
	}
	return false
}

// NewSessionStorage returns SQLite storage for .db/.sqlite paths and the
// JSON file storage otherwise.
func NewSessionStorage(path string) (telegram.SessionStorage, error) {
	if !IsSQLitePath(path) {
		return &telegram.FileSessionStorage{Path: path}, nil
	}
	return OpenSQLiteSession(path)
}

// RemoveSession deletes a stored session (JSON file or SQLite database).
func RemoveSession(path string) {
	_ = os.Remove(path)
	if IsSQLitePath(path) {
		_ = os.Remove(path + "-wal")
		_ = os.Remove(path + "-shm")
	}
}

// SQLiteSession stores the MTProto session in a SQLite table.
type SQLiteSession struct {
	db *sql.DB
	mu sync.Mutex
}

const sessionKey = "default"

func OpenSQLiteSession(path string) (*SQLiteSession, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("mkdir: %w", err)
	}

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite(%s): %w", path, err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS sessions (
		name       TEXT PRIMARY KEY,
		data       BLOB NOT NULL,
		updated_at INTEGER NOT NULL DEFAULT (unixepoch())
	)`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create sessions table: %w", err)
	}
	_ = os.Chmod(path, 0600)

	return &SQLiteSession{db: db}, nil
}

func (s *SQLiteSession) LoadSession(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT data FROM sessions WHERE name = ?`, sessionKey).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, session.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	return data, nil
}

func (s *SQLiteSession) StoreSession(ctx context.Context, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (name, data, updated_at) VALUES (?, ?, unixepoch())
		ON CONFLICT(name) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`, sessionKey, data)
	if err != nil {
		return fmt.Errorf("store session: %w", err)
	}
	return nil
}

func (s *SQLiteSession) Close() error { return s.db.Close() }
