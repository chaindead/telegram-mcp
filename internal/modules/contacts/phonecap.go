package contacts

import (
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Phone lookups (contacts.resolvePhone) are the lookups Telegram watches most
// closely, so they get a daily cap that survives restarts and a minimum gap.
const (
	DefaultPhoneLookupsPerDay = 10
	phoneLookupGap            = 30 * time.Second
)

type phoneCap struct {
	mu       sync.Mutex
	db       *sql.DB
	account  string
	perDay   int
	attempts []time.Time
	now      func() time.Time
}

func newPhoneCap(db *sql.DB, account string, perDay int) (*phoneCap, error) {
	p := &phoneCap{db: db, account: account, perDay: perDay, now: time.Now}
	if db == nil {
		return p, nil
	}
	if err := kernel.EnsureAccountTables(db); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT at FROM phone_lookups WHERE account = ? AND at >= ?`, account, p.now().Add(-24*time.Hour).Unix())
	if err != nil {
		return nil, fmt.Errorf("load phone_lookups: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		if err := rows.Scan(&at); err != nil {
			return nil, err
		}
		p.attempts = append(p.attempts, time.Unix(at, 0))
	}
	return p, rows.Err()
}

// SetPhoneLookupsPerDay changes the daily cap; 0 disables phone lookups.
func (c *Module) SetPhoneLookupsPerDay(n int) {
	if c.phones == nil {
		c.phones = &phoneCap{now: time.Now}
	}
	c.phones.mu.Lock()
	c.phones.perDay = n
	c.phones.mu.Unlock()
}

// Take counts one lookup or refuses. Every admitted attempt counts, whatever
// Telegram answers.
func (p *phoneCap) Take() error {
	return p.takeN(1)
}

// takeN counts n lookups made in one request (contacts.importContacts with
// n numbers): the gap applies once, the daily cap to all n.
func (p *phoneCap) takeN(n int) error {
	if p == nil {
		return fmt.Errorf("refused: phone lookups are disabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.perDay <= 0 {
		return fmt.Errorf("refused: phone lookups are disabled (TG_PHONE_LOOKUPS_PER_DAY=0)")
	}
	now := p.now()
	kept := p.attempts[:0]
	for _, at := range p.attempts {
		if at.After(now.Add(-24 * time.Hour)) {
			kept = append(kept, at)
		}
	}
	p.attempts = kept

	if n := len(p.attempts); n > 0 {
		if wait := p.attempts[n-1].Add(phoneLookupGap).Sub(now); wait > 0 {
			return fmt.Errorf("refused: phone lookups are spaced %s apart; nothing was sent to Telegram, retry in %s", phoneLookupGap, wait.Round(time.Second))
		}
	}
	if n > p.perDay {
		return fmt.Errorf("refused: %d numbers is more than the daily limit of %d phone lookups", n, p.perDay)
	}
	if len(p.attempts)+n > p.perDay {
		wait := p.attempts[len(p.attempts)+n-1-p.perDay].Add(24 * time.Hour).Sub(now)
		left := p.perDay - len(p.attempts)
		return fmt.Errorf("refused: %d phone lookups left of %d per 24 hours, %d needed; nothing was sent to Telegram, retry in %s", left, p.perDay, n, wait.Round(time.Minute))
	}

	for i := 0; i < n; i++ {
		p.attempts = append(p.attempts, now)
		if p.db != nil {
			if _, err := p.db.Exec(`INSERT INTO phone_lookups (account, at) VALUES (?, ?)`, p.account, now.Unix()); err != nil {
				return fmt.Errorf("refused: the lookup could not be counted: %w", err)
			}
		}
	}
	return nil
}
