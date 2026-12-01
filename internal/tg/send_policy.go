package tg

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// SendPolicy controls real message sending. The zero value disables it.
type SendPolicy struct {
	Enabled bool
	// Allow, when non-empty, is the only set of dialogs messages may be sent to
	// (names as accepted by the tools, plus "me" for Saved Messages).
	// When empty, sending is allowed only to dialogs that already exist.
	Allow []string

	MinInterval time.Duration // between two sends
	MaxPerHour  int           // sends in any rolling hour
	MaxSameText int           // different dialogs the same text may go to per hour
}

func DefaultSendPolicy() SendPolicy {
	return SendPolicy{
		MinInterval: 3 * time.Second,
		MaxPerHour:  20,
		MaxSameText: 2,
	}
}

type sentRecord struct {
	PeerKey  string
	TextHash string
	At       time.Time
}

// sendLog remembers recent sends (persisted when a SQLite session is used)
// so limits survive restarts.
type sendLog struct {
	mu     sync.Mutex
	db     *sql.DB
	recent []sentRecord
	now    func() time.Time
}

func newSendLog(db *sql.DB) (*sendLog, error) {
	l := &sendLog{db: db, now: time.Now}
	if db == nil {
		return l, nil
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS sent_messages (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		peer       TEXT    NOT NULL,
		text_hash  TEXT    NOT NULL,
		message_id INTEGER NOT NULL DEFAULT 0,
		scheduled  INTEGER NOT NULL DEFAULT 0,
		sent_at    INTEGER NOT NULL
	)`); err != nil {
		return nil, fmt.Errorf("create sent_messages table: %w", err)
	}

	rows, err := db.Query(`SELECT peer, text_hash, sent_at FROM sent_messages WHERE sent_at >= ?`,
		l.now().Add(-time.Hour).Unix())
	if err != nil {
		return nil, fmt.Errorf("load sent_messages: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var r sentRecord
		var at int64
		if err := rows.Scan(&r.PeerKey, &r.TextHash, &at); err != nil {
			return nil, err
		}
		r.At = time.Unix(at, 0)
		l.recent = append(l.recent, r)
	}

	return l, rows.Err()
}

func textHash(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:8])
}

func (l *sendLog) prune() {
	cutoff := l.now().Add(-time.Hour)
	kept := l.recent[:0]
	for _, r := range l.recent {
		if r.At.After(cutoff) {
			kept = append(kept, r)
		}
	}
	l.recent = kept
}

// check returns how long to wait before sending (0 = now) or an error if the
// send must be refused. Must be called with l.mu held.
func (l *sendLog) check(p SendPolicy, peerKey, hash string) (time.Duration, error) {
	l.prune()

	if p.MaxPerHour > 0 && len(l.recent) >= p.MaxPerHour {
		oldest := l.recent[0].At
		return 0, fmt.Errorf("send limit reached: %d messages in the last hour; next slot in %s",
			p.MaxPerHour, oldest.Add(time.Hour).Sub(l.now()).Round(time.Second))
	}

	if p.MaxSameText > 0 {
		peers := map[string]bool{}
		for _, r := range l.recent {
			if r.TextHash == hash && r.PeerKey != peerKey {
				peers[r.PeerKey] = true
			}
		}
		if len(peers) >= p.MaxSameText {
			return 0, fmt.Errorf("refused: the same text was already sent to %d other chats in the last hour", len(peers))
		}
	}

	if n := len(l.recent); n > 0 && p.MinInterval > 0 {
		if wait := l.recent[n-1].At.Add(p.MinInterval).Sub(l.now()); wait > 0 {
			return wait, nil
		}
	}

	return 0, nil
}

// record must be called with l.mu held.
func (l *sendLog) record(peerKey, hash string, messageID int, scheduled bool) {
	at := l.now()
	l.recent = append(l.recent, sentRecord{PeerKey: peerKey, TextHash: hash, At: at})

	if l.db != nil {
		_, _ = l.db.Exec(`INSERT INTO sent_messages (peer, text_hash, message_id, scheduled, sent_at) VALUES (?, ?, ?, ?, ?)`,
			peerKey, hash, messageID, scheduled, at.Unix())
	}
}

// parseSchedule accepts RFC3339 or "YYYY-MM-DD HH:MM" in local time.
func parseSchedule(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}

	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("schedule_at %q: use RFC3339 or \"YYYY-MM-DD HH:MM\" (local time)", s)
	}

	if t.Before(now.Add(30 * time.Second)) {
		return time.Time{}, fmt.Errorf("schedule_at %s is not in the future", t.Format(time.DateTime))
	}
	if t.After(now.AddDate(0, 0, 365)) {
		return time.Time{}, fmt.Errorf("schedule_at %s is more than a year ahead", t.Format(time.DateTime))
	}

	return t, nil
}
