package tg

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gotd/td/tg"
	"golang.org/x/time/rate"
)

// chatAccess holds TG_ALLOWED_CHATS and TG_BLOCKED_CHATS.
//
// Blocked chats are refused by every tool and hidden from listings.
// With an allow list, write and destructive tools only work inside it;
// read tools are not limited by it.
type chatAccess struct {
	allow, block []string

	mu        sync.Mutex
	loaded    bool
	allowKeys map[string]bool
	blockKeys map[string]bool
}

const selfKey = "self"

// SetChatAccess configures the allow and block lists (dialog names in any
// form the resolver accepts). Names are resolved on first use.
func (c *Client) SetChatAccess(allow, block []string) {
	c.access = &chatAccess{allow: allow, block: block}
}

func (a *chatAccess) empty() bool {
	return a == nil || (len(a.allow) == 0 && len(a.block) == 0)
}

func inputPeerKey(p tg.InputPeerClass) string {
	if _, ok := p.(*tg.InputPeerSelf); ok {
		return selfKey
	}
	kind, id := inputPeerKindID(p)
	if kind == "" {
		return ""
	}
	return peerKey(kind, id)
}

// loadAccess resolves the configured names once. It fails closed: a name that
// cannot be resolved stops every call until the configuration is fixed.
func (c *Client) loadAccess(ctx context.Context, api *tg.Client) error {
	a := c.access
	if a.empty() {
		return nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loaded {
		return nil
	}

	resolve := func(names []string, list string) (map[string]bool, error) {
		keys := map[string]bool{}
		for _, name := range names {
			p, err := c.resolvePeerRaw(ctx, api, name)
			if err != nil {
				return nil, fmt.Errorf("%s entry %q: %w", list, name, err)
			}
			keys[inputPeerKey(p)] = true
		}
		return keys, nil
	}

	allowKeys, err := resolve(a.allow, "TG_ALLOWED_CHATS")
	if err != nil {
		return err
	}
	blockKeys, err := resolve(a.block, "TG_BLOCKED_CHATS")
	if err != nil {
		return err
	}

	// Saved Messages also appears as the user's own id in listings.
	if allowKeys[selfKey] || blockKeys[selfKey] {
		users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
		if err != nil {
			return fmt.Errorf("resolve own account: %w", err)
		}
		for _, u := range users {
			if self, ok := u.(*tg.User); ok {
				key := peerKey(PeerKindUser, self.ID)
				if allowKeys[selfKey] {
					allowKeys[key] = true
				}
				if blockKeys[selfKey] {
					blockKeys[key] = true
				}
			}
		}
	}

	a.allowKeys, a.blockKeys, a.loaded = allowKeys, blockKeys, true
	return nil
}

// checkAccess applies the access lists to a resolved chat.
func (c *Client) checkAccess(ctx context.Context, api *tg.Client, p tg.InputPeerClass, tier Tier) error {
	if c.access.empty() {
		return nil
	}
	if err := c.loadAccess(ctx, api); err != nil {
		return err
	}

	key := inputPeerKey(p)
	if c.access.blockKeys[key] {
		return errors.New("refused: this chat is in TG_BLOCKED_CHATS")
	}
	if tier >= TierWrite && len(c.access.allowKeys) > 0 && !c.access.allowKeys[key] {
		return errors.New("refused: this chat is not in TG_ALLOWED_CHATS")
	}
	return nil
}

// visibleFunc returns a predicate that hides blocked chats from listings.
func (c *Client) visibleFunc(ctx context.Context, api *tg.Client) (func(kind string, id int64) bool, error) {
	if c.access.empty() || len(c.access.block) == 0 {
		return func(string, int64) bool { return true }, nil
	}
	if err := c.loadAccess(ctx, api); err != nil {
		return nil, err
	}
	block := c.access.blockKeys
	return func(kind string, id int64) bool { return !block[peerKey(kind, id)] }, nil
}

// lookupCap limits lookups Telegram watches closely (username resolution).
// It refuses instead of waiting, so a model cannot loop on it.
type lookupCap struct {
	limiter *rate.Limiter
	what    string
}

func newLookupCap(what string, perHour, burst int) *lookupCap {
	return &lookupCap{
		limiter: rate.NewLimiter(rate.Every(time.Hour/time.Duration(perHour)), burst),
		what:    what,
	}
}

func (l *lookupCap) take() error {
	if l == nil {
		return nil
	}
	r := l.limiter.Reserve()
	if d := r.Delay(); d > 0 {
		r.Cancel()
		return fmt.Errorf("refused: %s limit reached, try again in %s or use a name from tg_dialogs", l.what, d.Round(time.Second))
	}
	return nil
}
