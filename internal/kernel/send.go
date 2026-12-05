package kernel

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

func RandomID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}

// SetSendPolicy enables or configures real sending.
func (c *Client) SetSendPolicy(p SendPolicy) {
	c.SendPolicy = p
}

// GuardedAction runs something other people will see (a message, forward,
// edit, pin, reaction, vote) under the send policy: sending must be enabled,
// the chat must pass the access lists and the recipient check, the minimum
// interval is waited out, and the action counts toward the hourly limit.
// contentKey identifies the content for the same-text check; an empty key
// skips the limits (for passive signals such as typing). fn returns the
// affected message id for the send log.
func (c *Client) GuardedAction(ctx context.Context, api *tg.Client, chat, contentKey string, scheduled bool, fn func(peer tg.InputPeerClass) (int, error)) error {
	p := c.SendPolicy
	if !p.Enabled {
		return errors.New("sending is disabled: set TG_ALLOW_SEND=1")
	}
	peer, err := c.ResolveTarget(ctx, api, chat, TierWrite)
	if err != nil {
		return err
	}
	if err := c.checkRecipient(ctx, api, peer); err != nil {
		return err
	}

	if contentKey == "" {
		_, err := fn(peer)
		return err
	}

	kind, id := InputPeerKindID(peer)
	return c.withSendLimits(ctx, PeerKey(kind, id), contentKey, scheduled, func() (int, error) { return fn(peer) })
}

// withSendLimits waits out the minimum interval, applies the hourly and
// same-text limits and records the send.
func (c *Client) withSendLimits(ctx context.Context, key, contentKey string, scheduled bool, fn func() (int, error)) error {
	// Serialized so the limits hold under concurrent tool calls.
	c.Sends.mu.Lock()
	defer c.Sends.mu.Unlock()

	wait, err := c.Sends.Check(c.SendPolicy, key, contentKey)
	if err != nil {
		return err
	}
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	msgID, err := fn()
	if err != nil {
		return err
	}
	c.Sends.Record(key, contentKey, msgID, scheduled)
	return nil
}

// GuardedBotAction runs a Bot API call that others will see (a post, an
// edit, a pin) under the same send policy as GuardedAction: sending must be
// enabled, the chat (kind and id as the Bot API reports them) must pass the
// access lists and TG_SEND_ALLOW, and the action counts toward the limits.
// The "dialog already exists" check is left to Telegram: a bot can only post
// where it was added. An empty contentKey skips the limits.
func (c *Client) GuardedBotAction(ctx context.Context, kind string, id int64, contentKey string, fn func() (int, error)) error {
	if !c.SendPolicy.Enabled {
		return errors.New("sending is disabled: set TG_ALLOW_SEND=1")
	}
	if !c.Access.Empty() || len(c.SendPolicy.Allow) > 0 {
		err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
			if err := c.checkAccess(ctx, api, bareInputPeer(kind, id), TierWrite); err != nil {
				return err
			}
			return c.checkSendAllow(ctx, api, kind, id)
		})
		if err != nil {
			return err
		}
	}
	if contentKey == "" {
		_, err := fn()
		return err
	}
	return c.withSendLimits(ctx, PeerKey(kind, id), contentKey, false, fn)
}

// bareInputPeer builds an InputPeer for comparing keys (no access hash).
func bareInputPeer(kind string, id int64) tg.InputPeerClass {
	switch kind {
	case PeerKindUser:
		return &tg.InputPeerUser{UserID: id}
	case PeerKindChat:
		return &tg.InputPeerChat{ChatID: id}
	default:
		return &tg.InputPeerChannel{ChannelID: id}
	}
}

// checkSendAllow applies TG_SEND_ALLOW when it is set.
func (c *Client) checkSendAllow(ctx context.Context, api *tg.Client, kind string, id int64) error {
	if len(c.SendPolicy.Allow) == 0 {
		return nil
	}
	for _, name := range c.SendPolicy.Allow {
		allowed, err := c.ResolvePeerRaw(ctx, api, name)
		if err != nil {
			continue
		}
		if ak, aid := InputPeerKindID(allowed); ak == kind && aid == id {
			return nil
		}
	}
	return errors.New("refused: this chat is not in TG_SEND_ALLOW")
}

// checkRecipient enforces the allow-list, or — without one — that the dialog
// already exists, so the tool never starts conversations with strangers.
func (c *Client) checkRecipient(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
	if _, ok := peer.(*tg.InputPeerSelf); ok {
		return nil
	}
	kind, id := InputPeerKindID(peer)

	if len(c.SendPolicy.Allow) > 0 {
		return c.checkSendAllow(ctx, api, kind, id)
	}

	if c.IsBot() {
		return c.botCanSend(ctx, api, peer)
	}

	res, err := api.MessagesGetPeerDialogs(ctx, []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: peer}})
	if err != nil {
		return fmt.Errorf("check dialog: %w", err)
	}
	c.Peers.Add(res.Users, res.Chats)

	hasHistory := false
	for _, d := range res.Dialogs {
		if dlg, ok := d.(*tg.Dialog); ok {
			if dk, did := PeerKindID(dlg.Peer); dk == kind && did == id && dlg.TopMessage > 0 {
				hasHistory = true
			}
		}
	}

	return CanSendTo(kind, id, hasHistory, res.Users, res.Chats)
}

// CanSendTo decides from the dialog entities whether this account may write
// there without the policy's allow-list: joined groups, channels it can post
// in, and people it already has messages with.
func CanSendTo(kind string, id int64, hasHistory bool, users []tg.UserClass, chats []tg.ChatClass) error {
	switch kind {
	case PeerKindUser:
		if !hasHistory {
			return errors.New("refused: no existing conversation with this user (add it to TG_SEND_ALLOW to allow)")
		}
		for _, u := range users {
			if v, ok := u.(*tg.User); ok && v.ID == id && v.Deleted {
				return errors.New("refused: deleted account")
			}
		}
		return nil

	case PeerKindChat:
		for _, cc := range chats {
			if v, ok := cc.(*tg.Chat); ok && v.ID == id {
				if v.Left || v.Deactivated {
					return errors.New("refused: you are not a member of this group")
				}
				return nil
			}
		}

	case PeerKindChannel:
		for _, cc := range chats {
			v, ok := cc.(*tg.Channel)
			if !ok || v.ID != id {
				continue
			}
			if v.Left {
				return errors.New("refused: you have not joined this channel or group")
			}
			if v.Broadcast && !v.Creator {
				rights, ok := v.GetAdminRights()
				if !ok || !rights.PostMessages {
					return errors.New("refused: you cannot post in this channel (not its owner or an admin who can post)")
				}
			}
			return nil
		}
	}

	return errors.New("refused: chat not found in your dialogs")
}

// SentMessageID extracts the new message id from the send result.
func SentMessageID(u tg.UpdatesClass, randomID int64) int {
	var list []tg.UpdateClass
	switch v := u.(type) {
	case *tg.UpdateShortSentMessage:
		return v.ID
	case *tg.Updates:
		list = v.Updates
	case *tg.UpdatesCombined:
		list = v.Updates
	}

	for _, up := range list {
		if m, ok := up.(*tg.UpdateMessageID); ok && m.RandomID == randomID {
			return m.ID
		}
	}
	for _, up := range list {
		switch m := up.(type) {
		case *tg.UpdateNewMessage:
			return m.Message.GetID()
		case *tg.UpdateNewChannelMessage:
			return m.Message.GetID()
		case *tg.UpdateNewScheduledMessage:
			return m.Message.GetID()
		}
	}
	return 0
}

// BotChatAccess applies TG_ALLOWED_CHATS and TG_BLOCKED_CHATS to a chat a
// Bot API tool works on (kind and id as the Bot API reports them).
func (c *Client) BotChatAccess(kind string, id int64, tier Tier) error {
	if c.Access.Empty() {
		return nil
	}
	return c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.checkAccess(ctx, api, bareInputPeer(kind, id), tier)
	})
}
