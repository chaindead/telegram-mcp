package kernel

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
	mu      sync.Mutex
	db      *sql.DB
	account string
	Recent  []sentRecord
	Now     func() time.Time
}

func NewSendLog(db *sql.DB, account string) (*sendLog, error) {
	l := &sendLog{db: db, account: account, Now: time.Now}
	if db == nil {
		return l, nil
	}
	if err := EnsureAccountTables(db); err != nil {
		return nil, err
	}

	rows, err := db.Query(`SELECT peer, text_hash, sent_at FROM sent_messages WHERE account = ? AND sent_at >= ?`,
		account, l.Now().Add(-time.Hour).Unix())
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
		l.Recent = append(l.Recent, r)
	}

	return l, rows.Err()
}

func TextHash(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:8])
}

func (l *sendLog) prune() {
	cutoff := l.Now().Add(-time.Hour)
	kept := l.Recent[:0]
	for _, r := range l.Recent {
		if r.At.After(cutoff) {
			kept = append(kept, r)
		}
	}
	l.Recent = kept
}

// Check returns how long to wait before sending (0 = now) or an error if the
// send must be refused. Must be called with l.mu held.
func (l *sendLog) Check(p SendPolicy, peerKey, hash string) (time.Duration, error) {
	l.prune()

	if p.MaxPerHour > 0 && len(l.Recent) >= p.MaxPerHour {
		oldest := l.Recent[0].At
		return 0, fmt.Errorf("send limit reached: %d messages in the last hour; next slot in %s",
			p.MaxPerHour, oldest.Add(time.Hour).Sub(l.Now()).Round(time.Second))
	}

	if p.MaxSameText > 0 {
		peers := map[string]bool{}
		for _, r := range l.Recent {
			if r.TextHash == hash && r.PeerKey != peerKey {
				peers[r.PeerKey] = true
			}
		}
		if len(peers) >= p.MaxSameText {
			return 0, fmt.Errorf("refused: the same text was already sent to %d other chats in the last hour", len(peers))
		}
	}

	if n := len(l.Recent); n > 0 && p.MinInterval > 0 {
		if wait := l.Recent[n-1].At.Add(p.MinInterval).Sub(l.Now()); wait > 0 {
			return wait, nil
		}
	}

	return 0, nil
}

// Record must be called with l.mu held.
func (l *sendLog) Record(peerKey, hash string, messageID int, scheduled bool) {
	at := l.Now()
	l.Recent = append(l.Recent, sentRecord{PeerKey: peerKey, TextHash: hash, At: at})

	if l.db != nil {
		_, _ = l.db.Exec(`INSERT INTO sent_messages (account, peer, text_hash, message_id, scheduled, sent_at) VALUES (?, ?, ?, ?, ?, ?)`, l.account,
			peerKey, hash, messageID, scheduled, at.Unix())
	}
}

// ParseSchedule accepts RFC3339 or "YYYY-MM-DD HH:MM" in local time.
func ParseSchedule(s string, now time.Time) (time.Time, error) {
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
