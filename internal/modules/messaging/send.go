package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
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
	Format     string `json:"format,omitempty" jsonschema:"enum=plain,enum=markdown,enum=html,description=Text format: plain (default)\\, markdown (**bold** _italic_ ~~strike~~ ||spoiler|| [text](url) > quote) or html (<b>\\, <i>\\, <u>\\, <s>\\, <a href>\\, <code>\\, <pre>\\, <blockquote>\\, <tg-spoiler>)"`
	ScheduleAt string `json:"schedule_at,omitempty" jsonschema:"description=Schedule with Telegram instead of sending now: RFC3339 or 'YYYY-MM-DD HH:MM' in local time. Scheduled messages can be edited or cancelled in the chat's Scheduled list"`
}

type SendResponse struct {
	Sent        bool   `json:"sent"`
	Chat        string `json:"chat"`
	MessageID   int    `json:"message_id,omitempty"`
	ScheduledAt string `json:"scheduled_at,omitempty"`
}

// SendMessage sends (or schedules) a text message, subject to the send policy.
func (c *Module) SendMessage(args SendArguments) (*mcp.ToolResponse, error) {
	p := c.SendPolicy
	if !p.Enabled {
		return nil, errors.New("sending is disabled: set TG_ALLOW_SEND=1 (tg_send saves a draft instead)")
	}
	text, entities, err := c.FormatText(args.Text, args.Format)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("text is empty")
	}
	if err := kernel.CheckLength("text", text, maxMessageLength); err != nil {
		return nil, err
	}

	schedule, err := kernel.ParseSchedule(args.ScheduleAt, time.Now())
	if err != nil {
		return nil, err
	}

	rsp := SendResponse{Chat: args.Name}
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		return c.GuardedAction(ctx, api, args.Name, kernel.TextHash(args.Text), !schedule.IsZero(), func(peer tg.InputPeerClass) (int, error) {
			rid, err := kernel.RandomID()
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
			rsp.MessageID = kernel.SentMessageID(updates, rid)
			if !schedule.IsZero() {
				rsp.ScheduledAt = schedule.Format(time.DateTime)
			}
			return rsp.MessageID, nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to send message: %w", err)
	}

	return kernel.JSONResponse(rsp)
}
