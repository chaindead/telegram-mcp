package messaging

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_delete_messages ----

// nolint:lll
type DeleteMessagesArguments struct {
	Chat          string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageIDs    []int  `json:"message_ids" jsonschema:"required,description=Ids of the messages to delete (max 100)"`
	OnlyForMe     bool   `json:"only_for_me,omitempty" jsonschema:"description=Private chats and basic groups: delete only on your side. Default deletes for everyone; channels and supergroups always delete for everyone"`
	IncludeOthers bool   `json:"include_others,omitempty" jsonschema:"description=Also delete messages written by other people (needs admin rights in groups). Without it only your own messages are deleted"`
	kernel.Confirm
}

type DeleteMessagesResponse struct {
	Chat        string `json:"chat"`
	Deleted     []int  `json:"deleted"`
	NotFound    []int  `json:"not_found,omitempty"`
	NotYours    []int  `json:"skipped_not_yours,omitempty"`
	ForEveryone bool   `json:"for_everyone"`
}

// splitOwn sorts fetched messages into own and other people's.
func splitOwn(peer tg.InputPeerClass, msgs []*tg.Message) (own, others []int) {
	_, self := peer.(*tg.InputPeerSelf)
	for _, m := range msgs {
		if self || m.Out {
			own = append(own, m.ID)
		} else {
			others = append(others, m.ID)
		}
	}
	return own, others
}

func (c *Module) DeleteMessages(args DeleteMessagesArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) == 0 || len(args.MessageIDs) > maxIDsPerCall {
		return nil, fmt.Errorf("message_ids: give 1 to %d ids", maxIDsPerCall)
	}

	rsp := DeleteMessagesResponse{Chat: args.Chat, Deleted: []int{}}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		// Ids are fetched first: for private chats and basic groups ids are
		// shared by the whole account, so only ids found in this chat are deleted.
		msgs, _, err := kernel.GetMessagesByID(ctx, api, peer, args.MessageIDs)
		if err != nil {
			return err
		}
		found := map[int]bool{}
		for _, m := range msgs {
			found[m.ID] = true
		}
		for _, id := range args.MessageIDs {
			if !found[id] {
				rsp.NotFound = append(rsp.NotFound, id)
			}
		}
		ids, others := splitOwn(peer, msgs)
		if args.IncludeOthers {
			ids = append(ids, others...)
		} else {
			rsp.NotYours = others
		}
		sort.Ints(ids)
		if len(ids) == 0 {
			return nil
		}

		if ch, ok := kernel.InputChannel(peer); ok {
			rsp.ForEveryone = true
			if _, err := api.ChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{Channel: ch, ID: ids}); err != nil {
				return fmt.Errorf("delete: %w", err)
			}
		} else {
			_, self := peer.(*tg.InputPeerSelf)
			rsp.ForEveryone = !args.OnlyForMe && !self
			if _, err := api.MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{ID: ids, Revoke: rsp.ForEveryone}); err != nil {
				return fmt.Errorf("delete: %w", err)
			}
		}
		rsp.Deleted = ids
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_delete_chat_history ----

// nolint:lll
type DeleteHistoryArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Private chat\\, basic group or supergroup: name from tg_dialogs\\, @username\\, link or marked id"`
	OnlyForMe bool   `json:"only_for_me,omitempty" jsonschema:"description=Private chats and basic groups: clear only your side (default deletes for everyone where Telegram allows). Supergroups need admin rights and always delete for everyone"`
	kernel.Confirm
}

type DeleteHistoryResponse struct {
	Chat        string `json:"chat"`
	Done        bool   `json:"done"`
	ForEveryone bool   `json:"for_everyone"`
}

func (c *Module) DeleteChatHistory(args DeleteHistoryArguments) (*mcp.ToolResponse, error) {
	rsp := DeleteHistoryResponse{Chat: args.Chat}
	err := c.DoTimeout(kernel.ExportTimeout, func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		if ch, ok := kernel.InputChannel(peer); ok {
			if _, err := api.ChannelsDeleteHistory(ctx, &tg.ChannelsDeleteHistoryRequest{Channel: ch, ForEveryone: true}); err != nil {
				return fmt.Errorf("delete history: %w", err)
			}
			rsp.Done, rsp.ForEveryone = true, true
			return nil
		}
		_, self := peer.(*tg.InputPeerSelf)
		rsp.ForEveryone = !args.OnlyForMe && !self
		// Telegram deletes in batches and returns an offset while more is left.
		for i := 0; i < kernel.MaxHistoryRounds; i++ {
			res, err := api.MessagesDeleteHistory(ctx, &tg.MessagesDeleteHistoryRequest{Peer: peer, Revoke: rsp.ForEveryone})
			if err != nil {
				return fmt.Errorf("delete history: %w", err)
			}
			if res.Offset == 0 {
				rsp.Done = true
				return nil
			}
		}
		return errors.New("history is very long: part of it was deleted, run the tool again to continue")
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete history: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_delete_scheduled_message ----

// nolint:lll
type DeleteScheduledArguments struct {
	Chat       string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageIDs []int  `json:"message_ids" jsonschema:"required,description=Scheduled message ids from tg_get_scheduled_messages (max 100)"`
	kernel.Confirm
}

func (c *Module) DeleteScheduledMessages(args DeleteScheduledArguments) (*mcp.ToolResponse, error) {
	if len(args.MessageIDs) == 0 || len(args.MessageIDs) > maxIDsPerCall {
		return nil, fmt.Errorf("message_ids: give 1 to %d ids", maxIDsPerCall)
	}
	rsp := DeleteMessagesResponse{Chat: args.Chat}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		// Scheduled ids are per chat, so the request is already scoped to it.
		if _, err := api.MessagesDeleteScheduledMessages(ctx, &tg.MessagesDeleteScheduledMessagesRequest{Peer: peer, ID: args.MessageIDs}); err != nil {
			return fmt.Errorf("delete scheduled: %w", err)
		}
		rsp.Deleted = args.MessageIDs
		rsp.ForEveryone = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete scheduled messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_unpin_all_messages ----

// nolint:lll
type UnpinAllArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	TopicID int    `json:"topic_id,omitempty" jsonschema:"description=Forum topic id: unpin only in this topic"`
	kernel.Confirm
}

func (c *Module) UnpinAllMessages(args UnpinAllArguments) (*mcp.ToolResponse, error) {
	rsp := kernel.ActionResponse{Chat: args.Chat}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		// Telegram answers unpinAll with FLOOD_WAIT when nothing is pinned,
		// so look first.
		search := &tg.MessagesSearchRequest{Peer: peer, Filter: &tg.InputMessagesFilterPinned{}, Limit: 1}
		req := &tg.MessagesUnpinAllMessagesRequest{Peer: peer}
		if args.TopicID > 0 {
			search.SetTopMsgID(args.TopicID)
			req.SetTopMsgID(args.TopicID)
		}
		raw, err := api.MessagesSearch(ctx, search)
		if err != nil {
			return fmt.Errorf("search pinned: %w", err)
		}
		msgs, _, _, _, err := kernel.MessagesOf(raw)
		if err != nil {
			return err
		}
		// The search also returns "pinned a message" service notices.
		pinned := false
		for _, mc := range msgs {
			if m, ok := mc.(*tg.Message); ok && m.Pinned {
				pinned = true
			}
		}
		if !pinned {
			rsp.Done, rsp.Note = true, "nothing was pinned"
			return nil
		}
		for i := 0; i < kernel.MaxHistoryRounds; i++ {
			res, err := api.MessagesUnpinAllMessages(ctx, req)
			if err != nil {
				return fmt.Errorf("unpin all: %w", err)
			}
			if res.Offset == 0 {
				rsp.Done = true
				return nil
			}
		}
		return errors.New("many pinned messages: part were unpinned, run the tool again to continue")
	})
	if err != nil {
		return nil, fmt.Errorf("failed to unpin messages: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
