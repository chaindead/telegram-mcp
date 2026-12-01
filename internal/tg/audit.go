package tg

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

// auditLog records every write and destructive tool call. It stores the
// target chat and a hash of the arguments, never message text.
type auditLog struct {
	db  *sql.DB
	now func() time.Time
}

// AuditEntry is one recorded call.
type AuditEntry struct {
	At       time.Time
	Tool     string
	Tier     string
	Chat     string
	OK       bool
	Error    string
	ArgsHash string
}

func newAuditLog(db *sql.DB) (*auditLog, error) {
	a := &auditLog{db: db, now: time.Now}
	if db == nil {
		return a, nil
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS audit_log (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		at        INTEGER NOT NULL,
		tool      TEXT    NOT NULL,
		tier      TEXT    NOT NULL,
		chat      TEXT    NOT NULL DEFAULT '',
		ok        INTEGER NOT NULL,
		error     TEXT    NOT NULL DEFAULT '',
		args_hash TEXT    NOT NULL
	)`); err != nil {
		return nil, fmt.Errorf("create audit_log table: %w", err)
	}

	return a, nil
}

// chatKeys are argument fields that name the chat(s) a call acts on.
var chatKeys = []string{"chat", "chat_id", "name", "names", "channel", "peer", "user", "user_id"}

// auditChat extracts the target chat(s) from tool arguments.
func auditChat(fields map[string]any) string {
	var chats []string
	for _, k := range chatKeys {
		switch v := fields[k].(type) {
		case string:
			if v != "" {
				chats = append(chats, v)
			}
		case float64:
			chats = append(chats, fmt.Sprintf("%.0f", v))
		case []any:
			for _, x := range v {
				chats = append(chats, fmt.Sprint(x))
			}
		}
	}
	return strings.Join(chats, ",")
}

func (a *auditLog) entry(tool string, tier Tier, args any, callErr error) AuditEntry {
	data, _ := json.Marshal(args)
	sum := sha256.Sum256(data)

	var fields map[string]any
	_ = json.Unmarshal(data, &fields)

	e := AuditEntry{
		At:       a.now(),
		Tool:     tool,
		Tier:     tier.String(),
		Chat:     auditChat(fields),
		OK:       callErr == nil,
		ArgsHash: hex.EncodeToString(sum[:8]),
	}
	if callErr != nil {
		e.Error = callErr.Error()
		if len(e.Error) > 300 {
			e.Error = e.Error[:300]
		}
	}
	return e
}

// Record stores one call. Failures to store are logged, never returned.
func (a *auditLog) Record(tool string, tier Tier, args any, callErr error) {
	e := a.entry(tool, tier, args, callErr)

	log.Info().Str("tool", e.Tool).Str("tier", e.Tier).Str("chat", e.Chat).Bool("ok", e.OK).Msg("audit")

	if a.db == nil {
		return
	}
	if _, err := a.db.Exec(`INSERT INTO audit_log (at, tool, tier, chat, ok, error, args_hash) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.At.Unix(), e.Tool, e.Tier, e.Chat, e.OK, e.Error, e.ArgsHash); err != nil {
		log.Warn().Err(err).Msg("Failed to write audit log")
	}
}

// Recent returns the latest n entries, newest first.
func (a *auditLog) Recent(n int) ([]AuditEntry, error) {
	if a.db == nil {
		return nil, nil
	}
	rows, err := a.db.Query(`SELECT at, tool, tier, chat, ok, error, args_hash FROM audit_log ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var at int64
		if err := rows.Scan(&at, &e.Tool, &e.Tier, &e.Chat, &e.OK, &e.Error, &e.ArgsHash); err != nil {
			return nil, err
		}
		e.At = time.Unix(at, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}
