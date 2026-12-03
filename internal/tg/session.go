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

// NewSessionStorage returns SQLite storage for .db/.sqlite paths (the
// account's row of the sessions table) and the JSON file storage otherwise
// (one account only).
func NewSessionStorage(path, account string) (telegram.SessionStorage, error) {
	if !IsSQLitePath(path) {
		if account != DefaultAccount {
			return nil, fmt.Errorf("several accounts need a SQLite session database (.db), not %s", filepath.Base(path))
		}
		return &telegram.FileSessionStorage{Path: path}, nil
	}
	db, err := OpenSQLiteDB(path)
	if err != nil {
		return nil, err
	}
	return &SQLiteSession{db: db, name: account, ownsDB: true}, nil
}

// ResetSession deletes one account's stored session and data. A JSON
// session file is removed; in a SQLite database only that account's rows
// go, other accounts stay.
func ResetSession(path, account string) error {
	if !IsSQLitePath(path) {
		_ = os.Remove(path)
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil // nothing stored yet
	}
	db, err := OpenSQLiteDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	return DeleteAccountData(db, account)
}

// SQLiteSession stores one account's MTProto session as a row of the
// sessions table (name = account label).
type SQLiteSession struct {
	db     *sql.DB
	name   string
	ownsDB bool
	mu     sync.Mutex
}

// NewAccountSession returns the session of one account in an open database.
func NewAccountSession(db *sql.DB, account string) *SQLiteSession {
	return &SQLiteSession{db: db, name: account}
}

// OpenSQLiteDB opens (or creates) the database that holds every account.
func OpenSQLiteDB(path string) (*sql.DB, error) {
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
	// Before the first move to per-account tables, keep a copy of the
	// database next to it (it holds the session: same 0600 mode).
	if migrate, err := needsAccountMigration(db); err != nil {
		_ = db.Close()
		return nil, err
	} else if migrate {
		backup := path + ".before-accounts"
		if _, err := os.Stat(backup); os.IsNotExist(err) {
			if _, err := db.Exec(`VACUUM INTO ?`, backup); err != nil {
				_ = db.Close()
				return nil, fmt.Errorf("back up before migration: %w", err)
			}
			_ = os.Chmod(backup, 0600)
		}
	}
	if err := ensureAccountTables(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0600)

	return db, nil
}

func (s *SQLiteSession) LoadSession(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT data FROM sessions WHERE name = ?`, s.name).Scan(&data)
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
		ON CONFLICT(name) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`, s.name, data)
	if err != nil {
		return fmt.Errorf("store session: %w", err)
	}
	return nil
}

// Close closes the database when this session opened it.
func (s *SQLiteSession) Close() error {
	if s.ownsDB {
		return s.db.Close()
	}
	return nil
}

// OpenSQLiteSession opens a database and the default account's session in it.
func OpenSQLiteSession(path string) (*SQLiteSession, error) {
	db, err := OpenSQLiteDB(path)
	if err != nil {
		return nil, err
	}
	return &SQLiteSession{db: db, name: DefaultAccount, ownsDB: true}, nil
}
