package messaging

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

const (
	historyPageSize = 100
	maxHistoryLimit = 500
	maxIDsPerCall   = 100
)

// collectHistory pages back from q (newest first) until limit messages,
// a message older than minDate (unix, 0 = none) or the start of the chat.
// keep, when set, decides which messages count. It returns the next
// offset_id to continue from, or 0 at the end.
func (c *Module) collectHistory(ctx context.Context, api *tg.Client, q kernel.HistoryQuery, limit, minDate int, keep func(*tg.Message) bool) ([]kernel.Message, int, error) {
	var out []kernel.Message
	for len(out) < limit {
		q.Limit = historyPageSize
		raw, err := kernel.FetchHistory(ctx, api, q)
		if err != nil {
			return nil, 0, fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return nil, 0, err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)

		for _, mc := range msgs {
			q.OffsetID, q.OffsetDate = mc.GetID(), 0
			m, ok := mc.(*tg.Message)
			if !ok {
				continue
			}
			if minDate > 0 && m.Date < minDate {
				return out, 0, nil
			}
			if keep != nil && !keep(m) {
				continue
			}
			out = append(out, e.Convert(m, false))
			if len(out) == limit {
				return out, m.ID, nil
			}
		}
		if len(msgs) < historyPageSize {
			return out, 0, nil
		}
	}
	return out, 0, nil
}

// ---- tg_get_messages ----

// nolint:lll
type GetMessagesArguments struct {
	Chat       string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Page       int    `json:"page,omitempty" jsonschema:"description=Page number starting at 1 (newest messages first)"`
	PageSize   int    `json:"page_size,omitempty" jsonschema:"description=Messages per page (default 20\\, max 100)"`
	TopicID    int    `json:"topic_id,omitempty" jsonschema:"description=Forum topic id (from tg_list_topics)"`
	MessageIDs []int  `json:"message_ids,omitempty" jsonschema:"description=Fetch exactly these message ids instead of a page (max 100)"`
}

type MessagesPage struct {
	Results  []kernel.Message `json:"results"`
	NotFound []int            `json:"not_found,omitempty"`
	Page     int              `json:"page,omitempty"`
	HasMore  bool             `json:"has_more,omitempty"`
	// NextOffsetID continues the listing (pass it as offset_id).
	NextOffsetID int `json:"next_offset_id,omitempty"`
}

// GetMessages returns one page of a chat's messages, or the given ids.
func (c *Module) GetMessages(args GetMessagesArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) > maxIDsPerCall {
		return nil, fmt.Errorf("at most %d message_ids per call", maxIDsPerCall)
	}
	page := kernel.Clamp(args.Page, 1, 1000)
	size := kernel.Clamp(args.PageSize, 20, historyPageSize)

	rsp := MessagesPage{Results: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}

		if len(args.MessageIDs) > 0 {
			msgs, e, err := kernel.GetMessagesByID(ctx, api, peer, args.MessageIDs)
			if err != nil {
				return err
			}
			found := map[int]bool{}
			for _, m := range msgs {
				found[m.ID] = true
				rsp.Results = append(rsp.Results, e.Convert(m, false))
			}
			for _, id := range args.MessageIDs {
				if !found[id] {
					rsp.NotFound = append(rsp.NotFound, id)
				}
			}
			return nil
		}

		raw, err := kernel.FetchHistory(ctx, api, kernel.HistoryQuery{Peer: peer, Topic: args.TopicID, AddOffset: (page - 1) * size, Limit: size})
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				rsp.Results = append(rsp.Results, e.Convert(m, false))
			}
		}
		rsp.Page, rsp.HasMore = page, len(msgs) >= size
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_history ----

// nolint:lll
type GetHistoryArguments struct {
	Chat     string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Limit    int    `json:"limit,omitempty" jsonschema:"description=Max messages (default 100\\, max 500)"`
	TopicID  int    `json:"topic_id,omitempty" jsonschema:"description=Forum topic id (from tg_list_topics)"`
	OffsetID int    `json:"offset_id,omitempty" jsonschema:"description=Continue below this message id (next_offset_id of the previous call)"`
}

// GetHistoryRecords returns the latest messages of a chat or topic, newest first.
func (c *Module) GetHistoryRecords(args GetHistoryArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 100, maxHistoryLimit)

	rsp := MessagesPage{Results: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		msgs, next, err := c.collectHistory(ctx, api, kernel.HistoryQuery{Peer: peer, Topic: args.TopicID, OffsetID: args.OffsetID}, limit, 0, nil)
		if err != nil {
			return err
		}
		rsp.Results = append(rsp.Results, msgs...)
		rsp.NextOffsetID = next
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get history: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_list_messages ----

// nolint:lll
type ListMessagesArguments struct {
	Chat     string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Query    string `json:"query,omitempty" jsonschema:"description=Only messages containing this text"`
	Since    string `json:"since,omitempty" jsonschema:"description=From this time: YYYY-MM-DD\\, 'YYYY-MM-DD HH:MM'\\, RFC3339 or 30m/24h/7d/2w back from now"`
	Until    string `json:"until,omitempty" jsonschema:"description=Up to this time (same formats; a bare date includes that whole day)"`
	TopicID  int    `json:"topic_id,omitempty" jsonschema:"description=Forum topic id (from tg_list_topics)"`
	Limit    int    `json:"limit,omitempty" jsonschema:"description=Max messages (default 20\\, max 500)"`
	OffsetID int    `json:"offset_id,omitempty" jsonschema:"description=Continue below this message id (next_offset_id of the previous call)"`
}

// ListMessages lists a chat's messages filtered by text, period and topic, newest first.
func (c *Module) ListMessages(args ListMessagesArguments) (*mcp.ToolResponse, error) {
	from, to, err := parseRange(args.Since, args.Until, time.Now())
	if err != nil {
		return nil, err
	}
	limit := kernel.Clamp(args.Limit, 20, maxHistoryLimit)

	rsp := MessagesPage{Results: []kernel.Message{}}
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}

		if args.Query == "" {
			q := kernel.HistoryQuery{Peer: peer, Topic: args.TopicID, OffsetID: args.OffsetID}
			if !to.IsZero() && args.OffsetID == 0 {
				q.OffsetDate = int(to.Unix()) + 1
			}
			msgs, next, err := c.collectHistory(ctx, api, q, limit, unixOrZero(from), nil)
			if err != nil {
				return err
			}
			rsp.Results, rsp.NextOffsetID = append(rsp.Results, msgs...), next
			return nil
		}

		offsetID := args.OffsetID
		for len(rsp.Results) < limit {
			req := &tg.MessagesSearchRequest{
				Peer:     peer,
				Q:        args.Query,
				Filter:   &tg.InputMessagesFilterEmpty{},
				MinDate:  unixOrZero(from),
				MaxDate:  unixOrZero(to),
				OffsetID: offsetID,
				Limit:    min(historyPageSize, limit-len(rsp.Results)),
			}
			if args.TopicID > 0 {
				req.SetTopMsgID(args.TopicID)
			}
			raw, err := api.MessagesSearch(ctx, req)
			if err != nil {
				return fmt.Errorf("search: %w", err)
			}
			msgs, users, chats, _, err := kernel.MessagesOf(raw)
			if err != nil {
				return err
			}
			c.Peers.Add(users, chats)
			e := kernel.NewEntities(users, chats)
			for _, mc := range msgs {
				offsetID = mc.GetID()
				if m, ok := mc.(*tg.Message); ok {
					rsp.Results = append(rsp.Results, e.Convert(m, false))
				}
			}
			if len(msgs) < req.Limit {
				offsetID = 0
				break
			}
		}
		rsp.NextOffsetID = offsetID
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_message_context ----

// nolint:lll
type MessageContextArguments struct {
	Chat        string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID   int    `json:"message_id" jsonschema:"required,description=The message to show context for"`
	ContextSize int    `json:"context_size,omitempty" jsonschema:"description=Messages before and after (default 3\\, max 20)"`
}

type ContextMessage struct {
	kernel.Message
	IsTarget bool `json:"is_target,omitempty"`
}

type MessageContextResponse struct {
	TargetMessageID int              `json:"target_message_id"`
	Results         []ContextMessage `json:"results"`
	// Replied holds messages that results reply to but that are outside the window.
	Replied []kernel.Message `json:"replied_messages,omitempty"`
}

// GetMessageContext returns a message with the messages around it, oldest first.
func (c *Module) GetMessageContext(args MessageContextArguments) (*mcp.ToolResponse, error) {
	if args.MessageID <= 0 {
		return nil, errors.New("message_id is required")
	}
	n := kernel.Clamp(args.ContextSize, 3, 20)

	rsp := MessageContextResponse{TargetMessageID: args.MessageID, Results: []ContextMessage{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}

		// One window around the target: add_offset -(n+1) starts n+1 messages
		// newer than it, so the window holds the newer, the target and the older.
		raw, err := kernel.FetchHistory(ctx, api, kernel.HistoryQuery{Peer: peer, OffsetID: args.MessageID, AddOffset: -(n + 1), Limit: 2*n + 2})
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)

		var target *tg.Message
		var older, newer []*tg.Message
		for _, mc := range msgs {
			m, ok := mc.(*tg.Message)
			if !ok {
				continue
			}
			switch {
			case m.ID == args.MessageID:
				target = m
			case m.ID < args.MessageID:
				older = append(older, m)
			default:
				newer = append(newer, m)
			}
		}
		if target == nil {
			got, ge, err := kernel.GetMessagesByID(ctx, api, peer, []int{args.MessageID})
			if err != nil {
				return err
			}
			if len(got) == 0 {
				return fmt.Errorf("message %d not found in this chat", args.MessageID)
			}
			target, e = got[0], ge
		}

		sort.Slice(older, func(i, j int) bool { return older[i].ID > older[j].ID })
		sort.Slice(newer, func(i, j int) bool { return newer[i].ID < newer[j].ID })
		older, newer = older[:min(n, len(older))], newer[:min(n, len(newer))]

		window := append(append(append([]*tg.Message{}, older...), target), newer...)
		sort.Slice(window, func(i, j int) bool { return window[i].ID < window[j].ID })

		inWindow := map[int]bool{}
		for _, m := range window {
			inWindow[m.ID] = true
		}
		var missing []int
		for _, m := range window {
			rec := e.Convert(m, false)
			rsp.Results = append(rsp.Results, ContextMessage{Message: rec, IsTarget: m.ID == args.MessageID})
			if rec.ReplyTo > 0 && !inWindow[rec.ReplyTo] {
				missing = append(missing, rec.ReplyTo)
				inWindow[rec.ReplyTo] = true
			}
		}
		if len(missing) > 0 {
			got, re, err := kernel.GetMessagesByID(ctx, api, peer, missing)
			if err != nil {
				return err
			}
			for _, m := range got {
				rsp.Replied = append(rsp.Replied, re.Convert(m, false))
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get message context: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_pinned_messages ----

type ChatArgumentsLimit struct {
	Chat  string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max messages (default 100\\, max 100)"`
}

// GetPinnedMessages lists the pinned messages of a chat, newest first.
func (c *Module) GetPinnedMessages(args ChatArgumentsLimit) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 100, 100)
	rsp := MessagesPage{Results: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		raw, err := api.MessagesSearch(ctx, &tg.MessagesSearchRequest{Peer: peer, Filter: &tg.InputMessagesFilterPinned{}, Limit: limit})
		if err != nil {
			return fmt.Errorf("search pinned: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		e := kernel.NewEntities(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				rsp.Results = append(rsp.Results, e.Convert(m, false))
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get pinned messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_message_reactions ----

// nolint:lll
type MessageReactionsArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id"`
	Limit     int    `json:"limit,omitempty" jsonschema:"description=Max people listed (default 50\\, max 100)"`
	Offset    string `json:"offset,omitempty" jsonschema:"description=next_offset of the previous call"`
}

type Reactor struct {
	Peer     kernel.ChatRef `json:"peer"`
	Reaction string         `json:"reaction"`
	Date     string         `json:"date,omitempty"`
	My       bool           `json:"my,omitempty"`
}

type MessageReactionsResponse struct {
	MessageID  int                    `json:"message_id"`
	Totals     []kernel.ReactionTotal `json:"totals"`
	Reactors   []Reactor              `json:"reactors"`
	Count      int                    `json:"count,omitempty"`
	NextOffset string                 `json:"next_offset,omitempty"`
	Note       string                 `json:"note,omitempty"`
}

// GetMessageReactions returns reaction totals of a message and who reacted, where Telegram shows it.
func (c *Module) GetMessageReactions(args MessageReactionsArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 50, 100)
	rsp := MessageReactionsResponse{MessageID: args.MessageID, Totals: []kernel.ReactionTotal{}, Reactors: []Reactor{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		msgs, _, err := kernel.GetMessagesByID(ctx, api, peer, []int{args.MessageID})
		if err != nil {
			return err
		}
		if len(msgs) == 0 {
			return fmt.Errorf("message %d not found in this chat", args.MessageID)
		}
		if t := kernel.ReactionTotals(msgs[0]); t != nil {
			rsp.Totals = t
		}
		if len(rsp.Totals) == 0 {
			return nil
		}
		if r, ok := msgs[0].GetReactions(); ok && !r.CanSeeList {
			rsp.Note = "Telegram does not show who reacted in this chat (channels and large groups)"
			return nil
		}

		req := &tg.MessagesGetMessageReactionsListRequest{Peer: peer, ID: args.MessageID, Limit: limit}
		if args.Offset != "" {
			req.SetOffset(args.Offset)
		}
		list, err := api.MessagesGetMessageReactionsList(ctx, req)
		if tgerr.Is(err, "BROADCAST_FORBIDDEN", "CHAT_ADMIN_REQUIRED", "MSG_ID_INVALID") {
			rsp.Note = "Telegram does not show who reacted in this chat"
			return nil
		}
		if err != nil {
			return fmt.Errorf("get reactions list: %w", err)
		}
		c.Peers.Add(list.Users, list.Chats)

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		e := kernel.NewEntities(list.Users, list.Chats)
		for _, r := range list.Reactions {
			if kind, id := kernel.PeerKindID(r.PeerID); !visible(kind, id) {
				continue
			}
			ref, ok := e.ChatRef(r.PeerID)
			if !ok {
				kind, id := kernel.PeerKindID(r.PeerID)
				ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
			}
			rsp.Reactors = append(rsp.Reactors, Reactor{Peer: ref, Reaction: kernel.ReactionString(r.Reaction), Date: kernel.FormatTime(r.Date), My: r.My})
		}
		rsp.Count, rsp.NextOffset = list.Count, list.NextOffset
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get reactions: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_scheduled_messages ----

// GetScheduledMessages lists the user's scheduled messages in a chat; date is when each will be sent.
func (c *Module) GetScheduledMessages(args kernel.ChatArguments) (*mcp.ToolResponse, error) {
	rsp := MessagesPage{Results: []kernel.Message{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		raw, err := api.MessagesGetScheduledHistory(ctx, &tg.MessagesGetScheduledHistoryRequest{Peer: peer})
		if err != nil {
			return fmt.Errorf("get scheduled messages: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		e := kernel.NewEntities(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				rsp.Results = append(rsp.Results, e.Convert(m, false))
			}
		}
		sort.Slice(rsp.Results, func(i, j int) bool { return rsp.Results[i].Ts < rsp.Results[j].Ts })
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get scheduled messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_drafts ----

type DraftInfo struct {
	Chat      kernel.ChatRef `json:"chat"`
	TopicID   int            `json:"topic_id,omitempty"`
	Text      string         `json:"text"`
	Date      string         `json:"date,omitempty"`
	ReplyTo   int            `json:"reply_to,omitempty"`
	NoWebpage bool           `json:"no_webpage,omitempty"`
}

type DraftsResponse struct {
	Results []DraftInfo `json:"results"`
	Count   int         `json:"count"`
}

// GetDrafts lists the unsent drafts of all chats.
func (c *Module) GetDrafts(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	rsp := DraftsResponse{Results: []DraftInfo{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		raw, err := api.MessagesGetAllDrafts(ctx)
		if err != nil {
			return fmt.Errorf("get drafts: %w", err)
		}
		var (
			updates []tg.UpdateClass
			users   []tg.UserClass
			chats   []tg.ChatClass
		)
		switch v := raw.(type) {
		case *tg.Updates:
			updates, users, chats = v.Updates, v.Users, v.Chats
		case *tg.UpdatesCombined:
			updates, users, chats = v.Updates, v.Users, v.Chats
		}
		c.Peers.Add(users, chats)

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}
		e := kernel.NewEntities(users, chats)
		for _, u := range updates {
			upd, ok := u.(*tg.UpdateDraftMessage)
			if !ok {
				continue
			}
			d, ok := upd.Draft.(*tg.DraftMessage)
			if !ok {
				continue
			}
			kind, id := kernel.PeerKindID(upd.Peer)
			if !visible(kind, id) {
				continue
			}
			ref, ok := e.ChatRef(upd.Peer)
			if !ok {
				ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
			}
			info := DraftInfo{Chat: ref, TopicID: upd.TopMsgID, Text: d.Message, NoWebpage: d.NoWebpage}
			if d.Date > 0 {
				info.Date = kernel.FormatTime(d.Date)
			}
			if r, ok := d.ReplyTo.(*tg.InputReplyToMessage); ok {
				info.ReplyTo = r.ReplyToMsgID
			}
			rsp.Results = append(rsp.Results, info)
		}
		rsp.Count = len(rsp.Results)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get drafts: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_list_inline_buttons ----

// nolint:lll
type InlineButtonsArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat or bot: name from tg_dialogs\\, @username\\, t.me link\\, marked id"`
	MessageID int    `json:"message_id,omitempty" jsonschema:"description=Message to inspect. Empty: the latest message with buttons"`
	Limit     int    `json:"limit,omitempty" jsonschema:"description=Recent messages to scan when message_id is empty (default 20\\, max 100)"`
}

type ButtonInfo struct {
	Index            int    `json:"index"`
	Row              int    `json:"row"`
	Col              int    `json:"col"`
	Text             string `json:"text"`
	Kind             string `json:"kind"`
	URL              string `json:"url,omitempty"`
	RequiresPassword bool   `json:"requires_password,omitempty"`
	Query            string `json:"query,omitempty"`
	SamePeer         bool   `json:"same_peer,omitempty"`
	CopyText         string `json:"copy_text,omitempty"`
	UserID           int64  `json:"user_id,omitempty"`
	Quiz             bool   `json:"quiz,omitempty"`
}

type InlineButtonsResponse struct {
	MessageID   int          `json:"message_id"`
	Date        string       `json:"date"`
	Keyboard    string       `json:"keyboard"`
	Placeholder string       `json:"placeholder,omitempty"`
	SingleUse   bool         `json:"single_use,omitempty"`
	Results     []ButtonInfo `json:"results"`
}

func buttonInfo(b tg.KeyboardButtonClass) ButtonInfo {
	info := ButtonInfo{Text: b.GetText(), Kind: "unknown"}
	switch v := b.(type) {
	case *tg.KeyboardButton:
		info.Kind = "text"
	case *tg.KeyboardButtonCallback:
		info.Kind, info.RequiresPassword = "callback", v.RequiresPassword
	case *tg.KeyboardButtonURL:
		info.Kind, info.URL = "url", v.URL
	case *tg.KeyboardButtonURLAuth:
		info.Kind, info.URL = "url_auth", v.URL
	case *tg.KeyboardButtonWebView:
		info.Kind, info.URL = "web_view", v.URL
	case *tg.KeyboardButtonSimpleWebView:
		info.Kind, info.URL = "web_app", v.URL
	case *tg.KeyboardButtonSwitchInline:
		info.Kind, info.Query, info.SamePeer = "switch_inline", v.Query, v.SamePeer
	case *tg.KeyboardButtonCopy:
		info.Kind, info.CopyText = "copy", v.CopyText
	case *tg.KeyboardButtonUserProfile:
		info.Kind, info.UserID = "user_profile", v.UserID
	case *tg.KeyboardButtonRequestPoll:
		info.Kind, info.Quiz = "request_poll", v.Quiz
	case *tg.KeyboardButtonRequestPhone:
		info.Kind = "request_phone"
	case *tg.KeyboardButtonRequestGeoLocation:
		info.Kind = "request_location"
	case *tg.KeyboardButtonRequestPeer:
		info.Kind = "request_peer"
	case *tg.KeyboardButtonGame:
		info.Kind = "game"
	case *tg.KeyboardButtonBuy:
		info.Kind = "buy"
	}
	if info.Text == "" {
		info.Text = "<no text>"
	}
	return info
}

// keyboardOf returns the buttons of a message, or ok=false when it has none.
func keyboardOf(m *tg.Message) (InlineButtonsResponse, bool) {
	rsp := InlineButtonsResponse{MessageID: m.ID, Date: kernel.FormatTime(m.Date), Results: []ButtonInfo{}}
	var rows []tg.KeyboardButtonRow
	switch v := m.ReplyMarkup.(type) {
	case *tg.ReplyInlineMarkup:
		rsp.Keyboard, rows = "inline", v.Rows
	case *tg.ReplyKeyboardMarkup:
		rsp.Keyboard, rows = "reply", v.Rows
		rsp.Placeholder, rsp.SingleUse = v.Placeholder, v.SingleUse
	default:
		return rsp, false
	}
	for r, row := range rows {
		for col, b := range row.Buttons {
			info := buttonInfo(b)
			info.Index, info.Row, info.Col = len(rsp.Results), r, col
			rsp.Results = append(rsp.Results, info)
		}
	}
	return rsp, len(rsp.Results) > 0
}

// ListInlineButtons lists the buttons of a message (bots, polls, links). It never presses them.
func (c *Module) ListInlineButtons(args InlineButtonsArguments) (*mcp.ToolResponse, error) {
	limit := kernel.Clamp(args.Limit, 20, historyPageSize)
	var rsp InlineButtonsResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}

		if args.MessageID > 0 {
			msgs, _, err := kernel.GetMessagesByID(ctx, api, peer, []int{args.MessageID})
			if err != nil {
				return err
			}
			if len(msgs) == 0 {
				return fmt.Errorf("message %d not found in this chat", args.MessageID)
			}
			kb, ok := keyboardOf(msgs[0])
			if !ok {
				return fmt.Errorf("message %d has no buttons", args.MessageID)
			}
			rsp = kb
			return nil
		}

		raw, err := kernel.FetchHistory(ctx, api, kernel.HistoryQuery{Peer: peer, Limit: limit})
		if err != nil {
			return fmt.Errorf("get history: %w", err)
		}
		msgs, users, chats, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		c.Peers.Add(users, chats)
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok {
				if kb, ok := keyboardOf(m); ok {
					rsp = kb
					return nil
				}
			}
		}
		return fmt.Errorf("no message with buttons among the last %d", limit)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list buttons: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_list_calls ----

// nolint:lll
type ListCallsArguments struct {
	Chat  string `json:"chat,omitempty" jsonschema:"description=Only calls with this user. Empty: all calls"`
	Since string `json:"since,omitempty" jsonschema:"description=From this time: YYYY-MM-DD\\, 'YYYY-MM-DD HH:MM'\\, RFC3339 or 30m/24h/7d/2w back from now"`
	Until string `json:"until,omitempty" jsonschema:"description=Up to this time (same formats; a bare date includes that whole day)"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max calls (default 50\\, max 500)"`
}

type CallInfo struct {
	ID        int            `json:"id"`
	Peer      kernel.ChatRef `json:"peer"`
	Date      string         `json:"date"`
	Direction string         `json:"direction"`
	Duration  int            `json:"duration"`
	EndReason string         `json:"end_reason,omitempty"`
	Video     bool           `json:"video,omitempty"`
}

type ListCallsResponse struct {
	Results []CallInfo `json:"results"`
}

func callEndReason(r tg.PhoneCallDiscardReasonClass) string {
	switch r.(type) {
	case *tg.PhoneCallDiscardReasonMissed:
		return "missed"
	case *tg.PhoneCallDiscardReasonBusy:
		return "busy"
	case *tg.PhoneCallDiscardReasonHangup:
		return "hangup"
	case *tg.PhoneCallDiscardReasonDisconnect:
		return "disconnect"
	case *tg.PhoneCallDiscardReasonAllowGroupCall:
		return "group_call"
	}
	return ""
}

// ListCalls lists the account's phone and video calls, newest first.
func (c *Module) ListCalls(args ListCallsArguments) (*mcp.ToolResponse, error) {
	from, to, err := parseRange(args.Since, args.Until, time.Now())
	if err != nil {
		return nil, err
	}
	limit := kernel.Clamp(args.Limit, 50, maxHistoryLimit)

	rsp := ListCallsResponse{Results: []CallInfo{}}
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var peer tg.InputPeerClass = &tg.InputPeerEmpty{}
		if args.Chat != "" {
			p, err := c.ResolvePeer(ctx, api, args.Chat)
			if err != nil {
				return err
			}
			if _, ok := kernel.InputUser(p); !ok {
				return errors.New("calls exist only with users: chat must be a user")
			}
			peer = p
		}
		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}

		offsetID := 0
		for len(rsp.Results) < limit {
			req := &tg.MessagesSearchRequest{
				Peer:     peer,
				Filter:   &tg.InputMessagesFilterPhoneCalls{},
				MinDate:  unixOrZero(from),
				MaxDate:  unixOrZero(to),
				OffsetID: offsetID,
				Limit:    min(historyPageSize, limit-len(rsp.Results)),
			}
			raw, err := api.MessagesSearch(ctx, req)
			if err != nil {
				return fmt.Errorf("search calls: %w", err)
			}
			msgs, users, chats, _, err := kernel.MessagesOf(raw)
			if err != nil {
				return err
			}
			c.Peers.Add(users, chats)
			e := kernel.NewEntities(users, chats)

			prev := offsetID
			for _, mc := range msgs {
				offsetID = mc.GetID()
				m, ok := mc.(*tg.MessageService)
				if !ok {
					continue
				}
				call, ok := m.Action.(*tg.MessageActionPhoneCall)
				if !ok {
					continue
				}
				kind, id := kernel.PeerKindID(m.PeerID)
				if !visible(kind, id) {
					continue
				}
				ref, ok := e.ChatRef(m.PeerID)
				if !ok {
					ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
				}
				dir := "incoming"
				if m.Out {
					dir = "outgoing"
				}
				rsp.Results = append(rsp.Results, CallInfo{
					ID: m.ID, Peer: ref, Date: kernel.FormatTime(m.Date), Direction: dir,
					Duration: call.Duration, EndReason: callEndReason(call.Reason), Video: call.Video,
				})
			}
			if len(msgs) < req.Limit || offsetID == prev {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list calls: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_get_send_as ----

type SendAsEntry struct {
	Peer            kernel.ChatRef `json:"peer"`
	PremiumRequired bool           `json:"premium_required,omitempty"`
}

type SendAsResponse struct {
	Results []SendAsEntry `json:"results"`
}

// GetSendAs lists the identities the user can post as in a group or channel. It changes nothing.
func (c *Module) GetSendAs(args kernel.ChatArguments) (*mcp.ToolResponse, error) {
	rsp := SendAsResponse{Results: []SendAsEntry{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolvePeer(ctx, api, args.Chat)
		if err != nil {
			return err
		}
		if _, ok := kernel.InputChannel(peer); !ok {
			return errors.New("send-as identities exist only in supergroups and channels")
		}
		res, err := api.ChannelsGetSendAs(ctx, &tg.ChannelsGetSendAsRequest{Peer: peer})
		if tgerr.Is(err, "CHAT_ADMIN_REQUIRED", "PEER_ID_INVALID", "CHANNEL_INVALID") {
			return errors.New("this chat offers no send-as identities to you")
		}
		if err != nil {
			return fmt.Errorf("get send-as: %w", err)
		}
		c.Peers.Add(res.Users, res.Chats)
		e := kernel.NewEntities(res.Users, res.Chats)
		for _, p := range res.Peers {
			ref, ok := e.ChatRef(p.Peer)
			if !ok {
				kind, id := kernel.PeerKindID(p.Peer)
				ref = kernel.ChatRef{ChatID: kernel.MarkedID(kind, id)}
			}
			rsp.Results = append(rsp.Results, SendAsEntry{Peer: ref, PremiumRequired: p.PremiumRequired})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get send-as: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
