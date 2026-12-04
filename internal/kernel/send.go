package kernel

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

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
	key := PeerKey(kind, id)

	// Serialized so the limits hold under concurrent tool calls.
	c.Sends.mu.Lock()
	defer c.Sends.mu.Unlock()

	wait, err := c.Sends.Check(p, key, contentKey)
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

	msgID, err := fn(peer)
	if err != nil {
		return err
	}
	c.Sends.Record(key, contentKey, msgID, scheduled)
	return nil
}

// checkRecipient enforces the allow-list, or — without one — that the dialog
// already exists, so the tool never starts conversations with strangers.
func (c *Client) checkRecipient(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
	if _, ok := peer.(*tg.InputPeerSelf); ok {
		return nil
	}
	kind, id := InputPeerKindID(peer)

	if len(c.SendPolicy.Allow) > 0 {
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
