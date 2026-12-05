package kernel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/contracts"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
	"github.com/gotd/td/tg"
	"github.com/pkg/errors"
)

// peerOf converts a Peer from an API response into a cached Peer kind/id.
func PeerKindID(p tg.PeerClass) (string, int64) {
	switch v := p.(type) {
	case *tg.PeerUser:
		return PeerKindUser, v.UserID
	case *tg.PeerChat:
		return PeerKindChat, v.ChatID
	case *tg.PeerChannel:
		return PeerKindChannel, v.ChannelID
	default:
		return "", 0
	}
}

// ResolvePeer turns a dialog name into an InputPeer and refuses chats in
// TG_BLOCKED_CHATS. Use resolveTarget for tools that change a chat.
func (c *Client) ResolvePeer(ctx context.Context, api *tg.Client, name string) (tg.InputPeerClass, error) {
	return c.ResolveTarget(ctx, api, name, TierRead)
}

// ResolveTarget resolves a dialog name and applies the chat access lists
// for a tool of the given tier.
func (c *Client) ResolveTarget(ctx context.Context, api *tg.Client, name string, tier Tier) (tg.InputPeerClass, error) {
	p, err := c.ResolvePeerRaw(ctx, api, name)
	if err != nil {
		return nil, err
	}
	if err := c.checkAccess(ctx, api, p, tier); err != nil {
		return nil, err
	}
	return p, nil
}

// ResolvePeerRaw turns a dialog name into an InputPeer. Supported forms:
//
//	usr[id:access_hash]   user without username
//	cht[id]               basic group
//	chn[id:access_hash]   channel or supergroup without username
//	me                    Saved Messages
//	-100<id>              channel or supergroup known to the cache
//	-<id>                 basic group
//	<id>                  user known to the cache
//	t.me/<username>[/<message>], t.me/c/<id>[/<message>]
//	username / @username  resolved from the local cache first, then Telegram
func (c *Client) ResolvePeerRaw(ctx context.Context, api *tg.Client, name string) (tg.InputPeerClass, error) {
	name = strings.TrimSpace(name)
	isCustom := strings.Contains(name, "[") && strings.HasSuffix(name, "]")

	switch {
	case strings.HasPrefix(name, "usr[") && isCustom:
		var p tg.InputPeerUser
		if _, err := fmt.Sscanf(name, "usr[%d:%d]", &p.UserID, &p.AccessHash); err != nil {
			return nil, errors.Wrapf(err, "scan user peer(%q)", name)
		}
		return &p, nil
	case strings.HasPrefix(name, "chn[") && isCustom:
		var p tg.InputPeerChannel
		if _, err := fmt.Sscanf(name, "chn[%d:%d]", &p.ChannelID, &p.AccessHash); err != nil {
			return nil, errors.Wrapf(err, "scan channel peer(%q)", name)
		}
		return &p, nil
	case strings.HasPrefix(name, "cht[") && isCustom:
		var p tg.InputPeerChat
		if _, err := fmt.Sscanf(name, "cht[%d]", &p.ChatID); err != nil {
			return nil, errors.Wrapf(err, "scan chat peer(%q)", name)
		}
		return &p, nil
	}

	switch strings.ToLower(name) {
	case "me", "self", "saved", "saved messages":
		return &tg.InputPeerSelf{}, nil
	}

	if ref, ok := ParseLink(name); ok {
		if ref.invite {
			return nil, fmt.Errorf("%q is an invite link: join the chat first, then use its name from tg_dialogs", name)
		}
		if ref.channelID != 0 {
			return c.CachedPeer(PeerKindChannel, ref.channelID, name)
		}
		name = ref.Username
	}

	// Local contact aliases; "@name" always means a username.
	if !strings.HasPrefix(name, "@") {
		a, err := eventbus.Ask[contracts.ResolveAlias, contracts.AliasTarget](ctx, c.Bus, contracts.ResolveAlias{Alias: name})
		if err == nil && a.Found {
			return c.ResolvePeerRaw(ctx, api, a.Chat)
		}
	}

	if kind, id, ok := ParseNumericID(name); ok {
		if kind == PeerKindChat {
			return &tg.InputPeerChat{ChatID: id}, nil
		}
		return c.CachedPeer(kind, id, name)
	}

	username := strings.TrimPrefix(name, "@")
	if username == "" {
		return nil, errors.New("empty dialog name")
	}

	if peer, ok := c.Peers.ByUsername(username); ok {
		return peer.InputPeer(), nil
	}

	// contacts.resolveUsername is strictly rate limited by Telegram:
	// it is only called on a cache miss, and capped locally.
	if err := c.Lookups.Take(); err != nil {
		return nil, err
	}
	res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
	if err != nil {
		return nil, fmt.Errorf("resolve @%s: %w", username, err)
	}
	c.Peers.Add(res.Users, res.Chats)

	kind, id := PeerKindID(res.Peer)
	if peer, ok := c.Peers.Get(kind, id); ok {
		return peer.InputPeer(), nil
	}

	return nil, fmt.Errorf("resolve @%s: peer %s:%d not found in response", username, kind, id)
}

// CachedPeer returns a user or channel from the peer cache; an access hash
// is needed and only the cache can provide it for a bare id.
func (c *Client) CachedPeer(kind string, id int64, ref string) (tg.InputPeerClass, error) {
	if peer, ok := c.Peers.Get(kind, id); ok {
		return peer.InputPeer(), nil
	}
	// Telegram lets bots address users and channels by id alone (access
	// hash 0), the way the Bot API does.
	if c.IsBot() {
		switch kind {
		case PeerKindUser:
			return &tg.InputPeerUser{UserID: id}, nil
		case PeerKindChannel:
			return &tg.InputPeerChannel{ChannelID: id}, nil
		}
	}
	return nil, fmt.Errorf("%q is not known yet: list it with tg_dialogs or use its username", ref)
}

// ParseNumericID parses chigwell/Bot API style ids: -100<id> channel,
// -<id> basic group, <id> user.
func ParseNumericID(s string) (kind string, id int64, ok bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n == 0 {
		return "", 0, false
	}
	switch {
	case n > 0:
		return PeerKindUser, n, true
	case strings.HasPrefix(s, "-100") && len(s) > 4:
		id, err := strconv.ParseInt(s[4:], 10, 64)
		if err != nil || id == 0 {
			return "", 0, false
		}
		return PeerKindChannel, id, true
	default:
		return PeerKindChat, -n, true
	}
}

type linkRef struct {
	Username  string
	channelID int64
	invite    bool
}

// ParseLink understands t.me / telegram.me links.
func ParseLink(s string) (linkRef, bool) {
	l := s
	for _, prefix := range []string{"https://", "http://"} {
		l = strings.TrimPrefix(l, prefix)
	}
	switch {
	case strings.HasPrefix(l, "t.me/"):
		l = strings.TrimPrefix(l, "t.me/")
	case strings.HasPrefix(l, "telegram.me/"):
		l = strings.TrimPrefix(l, "telegram.me/")
	default:
		return linkRef{}, false
	}
	if i := strings.IndexAny(l, "?#"); i >= 0 {
		l = l[:i]
	}

	parts := strings.Split(strings.Trim(l, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return linkRef{}, false
	}

	switch {
	case strings.HasPrefix(parts[0], "+") || parts[0] == "joinchat":
		return linkRef{invite: true}, true
	case parts[0] == "c" && len(parts) >= 2:
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || id <= 0 {
			return linkRef{}, false
		}
		return linkRef{channelID: id}, true
	case parts[0] == "s" && len(parts) >= 2:
		return linkRef{Username: parts[1]}, true
	default:
		return linkRef{Username: parts[0]}, true
	}
}

// InputPeerKindID returns the cache kind and id of an InputPeer.
func InputPeerKindID(p tg.InputPeerClass) (string, int64) {
	switch v := p.(type) {
	case *tg.InputPeerUser:
		return PeerKindUser, v.UserID
	case *tg.InputPeerChat:
		return PeerKindChat, v.ChatID
	case *tg.InputPeerChannel:
		return PeerKindChannel, v.ChannelID
	default:
		return "", 0
	}
}

// DescribeInputPeer returns name and title for an InputPeer, using the cache
// for usernames and titles when it has them.
func (c *Client) DescribeInputPeer(p tg.InputPeerClass) (name, title string) {
	kind, id := InputPeerKindID(p)
	if peer, ok := c.Peers.Get(kind, id); ok {
		return peer.Name(), peer.Title
	}

	peer := Peer{Kind: kind, ID: id}
	switch v := p.(type) {
	case *tg.InputPeerUser:
		peer.AccessHash = v.AccessHash
	case *tg.InputPeerChannel:
		peer.AccessHash = v.AccessHash
	}
	return peer.Name(), ""
}
