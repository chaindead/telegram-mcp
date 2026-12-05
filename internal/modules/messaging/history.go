package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/pkg/errors"
)

const DefaultHistoryLimit = 50

type HistoryArguments struct {
	Name   string `json:"name" jsonschema:"required,description=Name of the dialog"`
	Offset int    `json:"offset,omitempty" jsonschema:"description=Offset for continuation"`
}

type HistoryResponse struct {
	Messages []kernel.MessageInfo `json:"messages"`
	Offset   int                  `json:"offset,omitempty"`
}

func (c *Module) GetHistory(args HistoryArguments) (*mcp.ToolResponse, error) {
	var messagesClass tg.MessagesMessagesClass
	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) (err error) {
		inputPeer, err := c.ResolvePeer(ctx, api, args.Name)
		if err != nil {
			return fmt.Errorf("get inputPeer from name: %w", err)
		}

		messagesClass, err = api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:     inputPeer,
			OffsetID: args.Offset,
			Limit:    DefaultHistoryLimit,
		})
		if err != nil {
			return fmt.Errorf("failed to get history: %w", err)
		}

		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to get history")
	}

	h, err := newHistory(messagesClass)
	if err != nil {
		return nil, errors.Wrap(err, "failed to process history")
	}
	c.Peers.Add(h.Users, h.Chats)

	rsp := HistoryResponse{
		Messages: h.Info(),
		Offset:   h.Offset(),
	}

	jsonData, err := json.Marshal(rsp)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal response")
	}

	return mcp.NewToolResponse(mcp.NewTextContent(string(jsonData))), nil
}

type history struct {
	tg.MessagesMessages
	users    map[int64]*tg.User
	channels map[int64]*tg.Channel
}

func (h *history) senderName(p tg.PeerClass) string {
	switch v := p.(type) {
	case *tg.PeerUser:
		if u, ok := h.users[v.UserID]; ok {
			return kernel.GetUsername(u)
		}
	case *tg.PeerChannel:
		if ch, ok := h.channels[v.ChannelID]; ok {
			return kernel.GetUsername(ch)
		}
	}
	return ""
}

func newHistory(raw tg.MessagesMessagesClass) (*history, error) {
	var h history
	switch m := raw.(type) {
	case *tg.MessagesMessages:
		h = history{MessagesMessages: *m}
	case *tg.MessagesMessagesSlice:
		h = history{MessagesMessages: tg.MessagesMessages{
			Messages: m.Messages,
			Users:    m.Users,
			Chats:    m.Chats,
		}}
	case *tg.MessagesChannelMessages:
		h = history{MessagesMessages: tg.MessagesMessages{
			Messages: m.Messages,
			Users:    m.Users,
			Chats:    m.Chats,
		}}
	default:
		return nil, fmt.Errorf("unexpected type: %T", raw)
	}

	h.users = make(map[int64]*tg.User)
	for _, u := range h.Users {
		if user, ok := u.(*tg.User); ok {
			h.users[user.ID] = user
		}
	}

	h.channels = make(map[int64]*tg.Channel)
	for _, c := range h.Chats {
		if ch, ok := c.(*tg.Channel); ok {
			h.channels[ch.ID] = ch
		}
	}

	return &h, nil
}

func (h *history) Info() []kernel.MessageInfo {
	messages := make([]kernel.MessageInfo, 0, len(h.Messages))

	for _, msg := range h.Messages {
		m, ok := msg.(*tg.Message)
		if !ok {
			continue
		}

		// In private chats and channels from_id is empty: the sender is the peer itself.
		from := m.FromID
		if from == nil {
			from = m.PeerID
		}
		who := h.senderName(from)

		messages = append(messages, kernel.MessageInfo{
			ID:   m.ID,
			Who:  who,
			When: time.Unix(int64(m.Date), 0).Format(time.DateTime),
			Text: m.Message,
			Ts:   m.Date,
		})
	}

	return messages
}

func (h *history) Offset() int {
	for i := len(h.Messages) - 1; i >= 0; i-- {
		if msg, ok := h.Messages[i].(*tg.Message); ok {
			return msg.ID
		}
	}

	return 0
}
