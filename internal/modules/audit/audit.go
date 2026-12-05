package audit

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/rs/zerolog/log"
)

// AuditLog records every write and destructive tool call. It stores the
// target chat and a hash of the arguments, never message text.
type AuditLog struct {
	db      *sql.DB
	account string
	now     func() time.Time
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

// NewAuditLog opens the audit log of one account; a nil db only logs.
func newAuditLog(db *sql.DB, account string) (*AuditLog, error) {
	a := &AuditLog{db: db, account: account, now: time.Now}
	if db == nil {
		return a, nil
	}
	if err := kernel.EnsureAccountTables(db); err != nil {
		return nil, err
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

func (a *AuditLog) entry(tool string, tier string, args any, callErr error) AuditEntry {
	data, _ := json.Marshal(args)
	sum := sha256.Sum256(data)

	var fields map[string]any
	_ = json.Unmarshal(data, &fields)

	e := AuditEntry{
		At:       a.now(),
		Tool:     tool,
		Tier:     tier,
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
func (a *AuditLog) Record(tool string, tier string, args any, callErr error) {
	e := a.entry(tool, tier, args, callErr)

	log.Info().Str("tool", e.Tool).Str("tier", e.Tier).Str("chat", e.Chat).Bool("ok", e.OK).Msg("audit")

	if a.db == nil {
		return
	}
	if _, err := a.db.Exec(`INSERT INTO audit_log (account, at, tool, tier, chat, ok, error, args_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.account, e.At.Unix(), e.Tool, e.Tier, e.Chat, e.OK, e.Error, e.ArgsHash); err != nil {
		log.Warn().Err(err).Msg("Failed to write audit log")
	}
}

// Recent returns the latest n entries, newest first.
func (a *AuditLog) Recent(n int) ([]AuditEntry, error) {
	if a.db == nil {
		return nil, nil
	}
	rows, err := a.db.Query(`SELECT at, tool, tier, chat, ok, error, args_hash FROM audit_log WHERE account = ? ORDER BY id DESC LIMIT ?`, a.account, n)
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
