package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_delete_chat ----

// nolint:lll
type DeleteChatArguments struct {
	Chat         string `json:"chat" jsonschema:"required,description=Group or channel you own: name from tg_dialogs\\, @username\\, link or marked id"`
	ConfirmTitle string `json:"confirm_title" jsonschema:"required,description=The chat's exact title\\, typed again so the wrong chat is never deleted"`
	kernel.Confirm
}

// DeleteChat deletes a group or channel for every member. Only the owner can.
func (c *Module) DeleteChat(args DeleteChatArguments) (*mcp.ToolResponse, error) {
	rsp := ChatChangeResponse{}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.Chat, kernel.TierDestructive)
		if err != nil {
			return err
		}
		rsp.Chat = c.chatRefOf(peer)
		title := rsp.Chat.Title
		if title == "" {
			return errors.New("the chat's title is not known yet: look it up with tg_get_chat first")
		}
		if strings.TrimSpace(args.ConfirmTitle) != title {
			return fmt.Errorf("confirm_title does not match the chat's title %q: nothing deleted", title)
		}
		switch p := peer.(type) {
		case *tg.InputPeerChannel:
			ch, _ := kernel.InputChannel(p)
			_, err = api.ChannelsDeleteChannel(ctx, ch)
		case *tg.InputPeerChat:
			_, err = api.MessagesDeleteChat(ctx, p.ChatID)
		default:
			return errors.New("only groups and channels can be deleted this way (use tg_delete_chat_history for a private chat)")
		}
		if err != nil {
			if strings.Contains(err.Error(), "CHAT_ADMIN_REQUIRED") {
				return errors.New("only the owner can delete this chat")
			}
			return fmt.Errorf("delete: %w", err)
		}
		rsp.Done, rsp.Note = true, "deleted for every member"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete chat: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
