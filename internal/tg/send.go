package tg

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

const maxMessageLength = 4096

// nolint:lll
type SendArguments struct {
	Name       string `json:"name" jsonschema:"required,description=Dialog name from tg_dialogs (username\\, usr[id:hash]\\, cht[id] or chn[id:hash]) or \"me\" for Saved Messages"`
	Text       string `json:"text" jsonschema:"required,description=Plain text of the message (up to 4096 characters)"`
	ReplyTo    int    `json:"reply_to,omitempty" jsonschema:"description=Message id (from tg_dialog) to reply to"`
	Silent     bool   `json:"silent,omitempty" jsonschema:"description=Send without notification sound"`
	Format     string `json:"format,omitempty" jsonschema:"enum=plain,enum=html,description=Text format: plain (default) or html (<b>\\, <i>\\, <u>\\, <s>\\, <a href>\\, <code>\\, <pre>\\, <blockquote>\\, <tg-spoiler>)"`
	ScheduleAt string `json:"schedule_at,omitempty" jsonschema:"description=Schedule with Telegram instead of sending now: RFC3339 or 'YYYY-MM-DD HH:MM' in local time. Scheduled messages can be edited or cancelled in the chat's Scheduled list"`
}

type SendResponse struct {
	Sent        bool   `json:"sent"`
	Chat        string `json:"chat"`
	MessageID   int    `json:"message_id,omitempty"`
	ScheduledAt string `json:"scheduled_at,omitempty"`
}

func randomID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}

// SetSendPolicy enables or configures real sending.
func (c *Client) SetSendPolicy(p SendPolicy) {
	c.sendPolicy = p
}

// SendMessage sends (or schedules) a text message, subject to the send policy.
func (c *Client) SendMessage(args SendArguments) (*mcp.ToolResponse, error) {
	p := c.sendPolicy
	if !p.Enabled {
		return nil, errors.New("sending is disabled: set TG_ALLOW_SEND=1 (tg_send saves a draft instead)")
	}
	text, entities, err := c.formatText(args.Text, args.Format)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("text is empty")
	}
	if err := checkLength("text", text, maxMessageLength); err != nil {
		return nil, err
	}

	schedule, err := parseSchedule(args.ScheduleAt, time.Now())
	if err != nil {
		return nil, err
	}

	rsp := SendResponse{Chat: args.Name}
	err = c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.guardedAction(ctx, api, args.Name, textHash(args.Text), !schedule.IsZero(), func(peer tg.InputPeerClass) (int, error) {
			rid, err := randomID()
			if err != nil {
				return 0, err
			}
			req := &tg.MessagesSendMessageRequest{
				Peer:     peer,
				Message:  text,
				RandomID: rid,
				Silent:   args.Silent,
			}
			if len(entities) > 0 {
				req.SetEntities(entities)
			}
			if args.ReplyTo > 0 {
				req.SetReplyTo(&tg.InputReplyToMessage{ReplyToMsgID: args.ReplyTo})
			}
			if !schedule.IsZero() {
				req.SetScheduleDate(int(schedule.Unix()))
			}

			updates, err := api.MessagesSendMessage(ctx, req)
			if err != nil {
				return 0, fmt.Errorf("send: %w", err)
			}

			rsp.Sent = true
			rsp.MessageID = sentMessageID(updates, rid)
			if !schedule.IsZero() {
				rsp.ScheduledAt = schedule.Format(time.DateTime)
			}
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send message: %w", err)
	}

	return jsonResponse(rsp)
}

// guardedAction runs something other people will see (a message, forward,
// edit, pin, reaction, vote) under the send policy: sending must be enabled,
// the chat must pass the access lists and the recipient check, the minimum
// interval is waited out, and the action counts toward the hourly limit.
// contentKey identifies the content for the same-text check; an empty key
// skips the limits (for passive signals such as typing). fn returns the
// affected message id for the send log.
func (c *Client) guardedAction(ctx context.Context, api *tg.Client, chat, contentKey string, scheduled bool, fn func(peer tg.InputPeerClass) (int, error)) error {
	p := c.sendPolicy
	if !p.Enabled {
		return errors.New("sending is disabled: set TG_ALLOW_SEND=1")
	}
	peer, err := c.resolveTarget(ctx, api, chat, TierWrite)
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

	kind, id := inputPeerKindID(peer)
	key := peerKey(kind, id)

	// Serialized so the limits hold under concurrent tool calls.
	c.sends.mu.Lock()
	defer c.sends.mu.Unlock()

	wait, err := c.sends.check(p, key, contentKey)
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
	c.sends.record(key, contentKey, msgID, scheduled)
	return nil
}

// checkRecipient enforces the allow-list, or — without one — that the dialog
// already exists, so the tool never starts conversations with strangers.
func (c *Client) checkRecipient(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
	if _, ok := peer.(*tg.InputPeerSelf); ok {
		return nil
	}
	kind, id := inputPeerKindID(peer)

	if len(c.sendPolicy.Allow) > 0 {
		for _, name := range c.sendPolicy.Allow {
			allowed, err := c.resolvePeerRaw(ctx, api, name)
			if err != nil {
				continue
			}
			if ak, aid := inputPeerKindID(allowed); ak == kind && aid == id {
				return nil
			}
		}
		return errors.New("refused: this chat is not in TG_SEND_ALLOW")
	}

	res, err := api.MessagesGetPeerDialogs(ctx, []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: peer}})
	if err != nil {
		return fmt.Errorf("check dialog: %w", err)
	}
	c.peers.Add(res.Users, res.Chats)

	hasHistory := false
	for _, d := range res.Dialogs {
		if dlg, ok := d.(*tg.Dialog); ok {
			if dk, did := peerKindID(dlg.Peer); dk == kind && did == id && dlg.TopMessage > 0 {
				hasHistory = true
			}
		}
	}

	return canSendTo(kind, id, hasHistory, res.Users, res.Chats)
}

// canSendTo decides from the dialog entities whether this account may write
// there without the policy's allow-list: joined groups, channels it can post
// in, and people it already has messages with.
func canSendTo(kind string, id int64, hasHistory bool, users []tg.UserClass, chats []tg.ChatClass) error {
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

// sentMessageID extracts the new message id from the send result.
func sentMessageID(u tg.UpdatesClass, randomID int64) int {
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
