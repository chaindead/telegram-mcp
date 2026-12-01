package tg

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/gotd/td/tg"
	"github.com/rs/zerolog/log"
)

// Peer kinds.
const (
	PeerKindUser    = "user"
	PeerKindChat    = "chat"
	PeerKindChannel = "channel"
)

// Peer is what is needed to address a user, group or channel later
// without asking Telegram to resolve it again.
type Peer struct {
	Kind       string
	ID         int64
	AccessHash int64
	Username   string
	Title      string
}

// Name returns the dialog name accepted by the tools: the username if there
// is one, otherwise usr[id:hash], cht[id] or chn[id:hash].
func (p Peer) Name() string {
	if p.Username != "" {
		return p.Username
	}
	switch p.Kind {
	case PeerKindUser:
		return fmt.Sprintf("usr[%d:%d]", p.ID, p.AccessHash)
	case PeerKindChat:
		return fmt.Sprintf("cht[%d]", p.ID)
	case PeerKindChannel:
		return fmt.Sprintf("chn[%d:%d]", p.ID, p.AccessHash)
	}
	return ""
}

func (p Peer) InputPeer() tg.InputPeerClass {
	switch p.Kind {
	case PeerKindUser:
		return &tg.InputPeerUser{UserID: p.ID, AccessHash: p.AccessHash}
	case PeerKindChat:
		return &tg.InputPeerChat{ChatID: p.ID}
	case PeerKindChannel:
		return &tg.InputPeerChannel{ChannelID: p.ID, AccessHash: p.AccessHash}
	default:
		return &tg.InputPeerEmpty{}
	}
}

// PeerCache remembers access hashes and usernames seen in API responses.
// With a SQLite session it is persisted next to the session.
type PeerCache struct {
	mu         sync.RWMutex
	byID       map[string]Peer // kind:id
	byUsername map[string]Peer // lowercase username
	db         *sql.DB
}

func peerKey(kind string, id int64) string { return fmt.Sprintf("%s:%d", kind, id) }

func NewPeerCache(db *sql.DB) (*PeerCache, error) {
	p := &PeerCache{
		byID:       make(map[string]Peer),
		byUsername: make(map[string]Peer),
		db:         db,
	}
	if db == nil {
		return p, nil
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS peers (
		kind        TEXT    NOT NULL,
		id          INTEGER NOT NULL,
		access_hash INTEGER NOT NULL DEFAULT 0,
		username    TEXT    NOT NULL DEFAULT '',
		updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
		PRIMARY KEY (kind, id)
	)`); err != nil {
		return nil, fmt.Errorf("create peers table: %w", err)
	}
	// Added after the first release of the table.
	if _, err := db.Exec(`ALTER TABLE peers ADD COLUMN title TEXT NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return nil, fmt.Errorf("migrate peers table: %w", err)
	}

	rows, err := db.Query(`SELECT kind, id, access_hash, username, title FROM peers`)
	if err != nil {
		return nil, fmt.Errorf("load peers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var peer Peer
		if err := rows.Scan(&peer.Kind, &peer.ID, &peer.AccessHash, &peer.Username, &peer.Title); err != nil {
			return nil, fmt.Errorf("scan peer: %w", err)
		}
		p.put(peer)
	}

	return p, rows.Err()
}

func (p *PeerCache) put(peer Peer) {
	p.byID[peerKey(peer.Kind, peer.ID)] = peer
	if peer.Username != "" {
		p.byUsername[strings.ToLower(peer.Username)] = peer
	}
}

func (p *PeerCache) Get(kind string, id int64) (Peer, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	peer, ok := p.byID[peerKey(kind, id)]
	return peer, ok
}

func (p *PeerCache) ByUsername(username string) (Peer, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	peer, ok := p.byUsername[strings.ToLower(strings.TrimPrefix(username, "@"))]
	return peer, ok
}

// Len returns the number of cached peers.
func (p *PeerCache) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.byID)
}

// Add records users and chats from an API response. Min constructors
// (whose access hash is only valid in the message context) are skipped.
func (p *PeerCache) Add(users []tg.UserClass, chats []tg.ChatClass) {
	var batch []Peer

	for _, uc := range users {
		u, ok := uc.(*tg.User)
		if !ok || u.Min || u.AccessHash == 0 {
			continue
		}
		batch = append(batch, Peer{Kind: PeerKindUser, ID: u.ID, AccessHash: u.AccessHash, Username: u.Username, Title: getTitle(u)})
	}

	for _, cc := range chats {
		switch c := cc.(type) {
		case *tg.Chat:
			batch = append(batch, Peer{Kind: PeerKindChat, ID: c.ID, Title: c.Title})
		case *tg.Channel:
			if c.Min || c.AccessHash == 0 {
				continue
			}
			batch = append(batch, Peer{Kind: PeerKindChannel, ID: c.ID, AccessHash: c.AccessHash, Username: c.Username, Title: c.Title})
		}
	}

	if len(batch) == 0 {
		return
	}

	p.mu.Lock()
	var changed []Peer
	for _, peer := range batch {
		if old, ok := p.byID[peerKey(peer.Kind, peer.ID)]; ok && old == peer {
			continue
		}
		if old, ok := p.byID[peerKey(peer.Kind, peer.ID)]; ok && old.Username != "" && old.Username != peer.Username {
			delete(p.byUsername, strings.ToLower(old.Username))
		}
		p.put(peer)
		changed = append(changed, peer)
	}
	p.mu.Unlock()

	if p.db != nil && len(changed) > 0 {
		if err := p.persist(changed); err != nil {
			log.Warn().Err(err).Msg("Failed to persist peers")
		}
	}
}

func (p *PeerCache) persist(peers []Peer) error {
	tx, err := p.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`INSERT INTO peers (kind, id, access_hash, username, title, updated_at)
		VALUES (?, ?, ?, ?, ?, unixepoch())
		ON CONFLICT(kind, id) DO UPDATE SET
			access_hash = excluded.access_hash,
			username    = excluded.username,
			title       = excluded.title,
			updated_at  = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, peer := range peers {
		if _, err := stmt.Exec(peer.Kind, peer.ID, peer.AccessHash, peer.Username, peer.Title); err != nil {
			return err
		}
	}

	return tx.Commit()
}
