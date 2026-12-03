package tg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/tg"
	"golang.org/x/time/rate"
)

// chatAccess holds TG_ALLOWED_CHATS and TG_BLOCKED_CHATS.
//
// Blocked chats are refused by every tool and hidden from listings.
// With an allow list, write and destructive tools only work inside it;
// read tools are not limited by it. An entry "chat#12" limits writes in
// that forum to topic 12.
type chatAccess struct {
	allow, block []string

	// topics holds "chat#topic" allow entries: chat name -> topic ids.
	topics map[string][]int

	mu        sync.Mutex
	loaded    bool
	allowKeys map[string]bool
	blockKeys map[string]bool
	// topicKeys lists the forum chats that are allowed only in some
	// topics, with those topic ids. A chat also allowed as a whole is not
	// in it.
	topicKeys map[string]map[int]bool
}

const selfKey = "self"

// SetChatAccess configures the allow and block lists (dialog names in any
// form the resolver accepts). Names are resolved on first use.
//
// An allow entry "chat#12" allows writes only in topic 12 of that forum.
func (c *Client) SetChatAccess(allow, block []string) {
	a := &chatAccess{block: block}
	for _, entry := range allow {
		if name, topic, ok := splitTopicEntry(entry); ok {
			if a.topics == nil {
				a.topics = map[string][]int{}
			}
			a.topics[name] = append(a.topics[name], topic)
			continue
		}
		a.allow = append(a.allow, entry)
	}
	c.access = a
}

// splitTopicEntry splits "chat#12" into the chat and the topic id.
func splitTopicEntry(entry string) (string, int, bool) {
	i := strings.LastIndex(entry, "#")
	if i <= 0 {
		return "", 0, false
	}
	topic, err := strconv.Atoi(entry[i+1:])
	if err != nil || topic <= 0 {
		return "", 0, false
	}
	return strings.TrimSpace(entry[:i]), topic, true
}

func (a *chatAccess) empty() bool {
	return a == nil || (len(a.allow) == 0 && len(a.block) == 0 && len(a.topics) == 0)
}

func (a *chatAccess) hasTopics() bool {
	return a != nil && len(a.topics) > 0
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

	topicKeys := map[string]map[int]bool{}
	for name, ids := range a.topics {
		p, err := c.resolvePeerRaw(ctx, api, name)
		if err != nil {
			return fmt.Errorf("TG_ALLOWED_CHATS entry %q: %w", name, err)
		}
		key := inputPeerKey(p)
		if allowKeys[key] {
			continue // the whole chat is allowed
		}
		if topicKeys[key] == nil {
			topicKeys[key] = map[int]bool{}
		}
		for _, id := range ids {
			topicKeys[key][id] = true
		}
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

	// A topic-limited chat passes the chat check; the tool wrapper then
	// checks the topic (see checkTopicScope).
	for key := range topicKeys {
		allowKeys[key] = true
	}

	a.allowKeys, a.blockKeys, a.topicKeys, a.loaded = allowKeys, blockKeys, topicKeys, true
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
