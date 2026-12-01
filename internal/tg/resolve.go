package tg

import (
	"context"
	"fmt"
	"strings"

	"github.com/gotd/td/tg"
	"github.com/pkg/errors"
)

// peerOf converts a Peer from an API response into a cached Peer kind/id.
func peerKindID(p tg.PeerClass) (string, int64) {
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

// resolvePeer turns a dialog name into an InputPeer. Supported forms:
//
//	usr[id:access_hash]   user without username
//	cht[id]               basic group
//	chn[id:access_hash]   channel or supergroup without username
//	username / @username  resolved from the local cache first, then Telegram
func (c *Client) resolvePeer(ctx context.Context, api *tg.Client, name string) (tg.InputPeerClass, error) {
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

	username := strings.TrimPrefix(name, "@")
	if username == "" {
		return nil, errors.New("empty dialog name")
	}

	if peer, ok := c.peers.ByUsername(username); ok {
		return peer.InputPeer(), nil
	}

	// contacts.resolveUsername is strictly rate limited by Telegram,
	// so it is only called on a cache miss.
	res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
	if err != nil {
		return nil, fmt.Errorf("resolve @%s: %w", username, err)
	}
	c.peers.Add(res.Users, res.Chats)

	kind, id := peerKindID(res.Peer)
	if peer, ok := c.peers.Get(kind, id); ok {
		return peer.InputPeer(), nil
	}

	return nil, fmt.Errorf("resolve @%s: peer %s:%d not found in response", username, kind, id)
}
