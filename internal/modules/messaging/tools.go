package messaging

import (
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the messaging module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_dialog", "Get messages of telegram dialog. name is the dialog name from tg_dialogs: username, usr[id:hash], cht[id] or chn[id:hash]", kernel.TierRead, c.GetHistory),
		kernel.NewTool(c.Client, "tg_send", "Save a draft message in a dialog (not sent; the user sends it)", kernel.TierWrite, c.SendDraft),
		kernel.NewTool(c.Client, "tg_read", "Mark dialog messages as read (all, or up to max_id)", kernel.TierWrite, c.ReadHistory),
		kernel.NewTool(c.Client, "tg_clear_draft", "Delete the unsent draft in a chat", kernel.TierWrite, c.ClearDraft),
		kernel.NewTool(c.Client, "tg_set_default_send_as", "Choose which identity (you or one of your channels) posts by default in a supergroup or channel comments. Changes a chat setting", kernel.TierWrite, c.SetDefaultSendAs),
		kernel.NewTool(c.Client, "tg_get_messages", "One page of a chat's or forum topic's messages (newest first), or exact message ids."+kernel.UntrustedNote, kernel.TierRead, c.GetMessages),
		kernel.NewTool(c.Client, "tg_get_history", "Latest messages of a chat or forum topic as full records (sender ids, replies, topic, reactions, buttons), with next_offset_id to page back."+kernel.UntrustedNote, kernel.TierRead, c.GetHistoryRecords),
		kernel.NewTool(c.Client, "tg_list_messages", "Messages of one chat filtered by text, period and forum topic, newest first."+kernel.UntrustedNote, kernel.TierRead, c.ListMessages),
		kernel.NewTool(c.Client, "tg_get_message_context", "A message with the messages before and after it, plus the messages they reply to."+kernel.UntrustedNote, kernel.TierRead, c.GetMessageContext),
		kernel.NewTool(c.Client, "tg_get_pinned_messages", "Pinned messages of a chat."+kernel.UntrustedNote, kernel.TierRead, c.GetPinnedMessages),
		kernel.NewTool(c.Client, "tg_get_message_reactions", "Reaction totals of a message and who reacted (where Telegram shows it)."+kernel.UntrustedNote, kernel.TierRead, c.GetMessageReactions),
		kernel.NewTool(c.Client, "tg_get_scheduled_messages", "Your scheduled (not yet sent) messages in a chat; date is when each will be sent."+kernel.UntrustedNote, kernel.TierRead, c.GetScheduledMessages),
		kernel.NewTool(c.Client, "tg_get_drafts", "Unsent drafts of all chats."+kernel.UntrustedNote, kernel.TierRead, c.GetDrafts),
		kernel.NewTool(c.Client, "tg_list_inline_buttons", "Buttons of a message (bot keyboards, links); lists them only and never presses them."+kernel.UntrustedNote, kernel.TierRead, c.ListInlineButtons),
		kernel.NewTool(c.Client, "tg_list_calls", "Phone and video calls: direction, duration, how they ended; all or with one user."+kernel.UntrustedNote, kernel.TierRead, c.ListCalls),
		kernel.NewTool(c.Client, "tg_get_send_as", "Identities you can post as in a supergroup or channel (yourself or channels you own). Changes nothing."+kernel.UntrustedNote, kernel.TierRead, c.GetSendAs),
		kernel.NewTool(c.Client, "tg_export_unread_messages", "Write the unread incoming messages of some chats to a JSON file in the export folder; returns the file path. Never marks them read", kernel.TierWrite, c.ExportUnreadMessages),
		kernel.NewTool(c.Client, "tg_search", "Search messages across all chats or inside one chat; filter by period, sender, chat kind and content type. Read-only", kernel.TierRead, c.Search),
		kernel.NewTool(c.Client, "tg_search_chats", "Find public channels, groups, bots and users by name, plus matching chats the user already has. Read-only", kernel.TierRead, c.SearchChats),
		kernel.NewTool(c.Client, "tg_export", "Export one chat's messages for a period (default last 24h) to a md, jsonl or csv file in the export folder; returns the file path. Read-only on Telegram", kernel.TierWrite, c.Export),
	)

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_delete_messages", "Delete up to 100 messages of one chat. Only your own unless include_others; for everyone unless only_for_me (channels and supergroups: always for everyone). Cannot be undone", kernel.TierDestructive, c.DeleteMessages),
		kernel.NewTool(c.Client, "tg_delete_chat_history", "Delete the whole message history of a private chat, basic group or supergroup (for everyone unless only_for_me). Cannot be undone", kernel.TierDestructive, c.DeleteChatHistory),
		kernel.NewTool(c.Client, "tg_delete_scheduled_messages", "Cancel scheduled messages of a chat (ids from tg_get_scheduled_messages)", kernel.TierDestructive, c.DeleteScheduledMessages),
		kernel.NewTool(c.Client, "tg_press_inline_button", "Press a bot's callback button, named by its exact text (see tg_list_inline_buttons). A button can confirm an order or a payment. Links are returned, never opened; buttons needing the 2FA password are refused", kernel.TierDestructive, c.PressInlineButton),
		kernel.NewTool(c.Client, "tg_unpin_all_messages", "Unpin every pinned message in a chat or forum topic", kernel.TierDestructive, c.UnpinAllMessages),
	)

	if c.SendPolicy.Enabled {
		tools = append(tools, kernel.NewTool(c.Client, "tg_send_message",
			fmt.Sprintf("Send a text message from the user's account (or schedule it with schedule_at). Really sends: use only when the user asked to send. Limited to existing conversations or TG_SEND_ALLOW, max %d per hour", c.SendPolicy.MaxPerHour),
			kernel.TierWrite, c.SendMessage))

		limit := fmt.Sprintf(" Shares the send policy and the %d per hour limit with tg_send_message", c.SendPolicy.MaxPerHour)
		// Everything below is visible to other people: same policy and hourly limit as tg_send_message.
		tools = append(tools,
			kernel.NewTool(c.Client, "tg_forward_messages", "Forward up to 20 messages to another chat (hide_author sends copies). Really sends."+limit, kernel.TierWrite, c.ForwardMessages),
			kernel.NewTool(c.Client, "tg_edit_message", "Change the text of one of your own messages. Others see the edit."+limit, kernel.TierWrite, c.EditMessage),
			kernel.NewTool(c.Client, "tg_pin_message", "Pin a message (silently unless notify=true)."+limit, kernel.TierWrite, c.PinMessage),
			kernel.NewTool(c.Client, "tg_unpin_message", "Unpin a message."+limit, kernel.TierWrite, c.UnpinMessage),
			kernel.NewTool(c.Client, "tg_send_reaction", "Put an emoji reaction on a message (replaces your earlier one)."+limit, kernel.TierWrite, c.SendReaction),
			kernel.NewTool(c.Client, "tg_remove_reaction", "Remove your reactions from a message."+limit, kernel.TierWrite, c.RemoveReaction),
			kernel.NewTool(c.Client, "tg_create_poll", "Send a poll or quiz. Really sends."+limit, kernel.TierWrite, c.CreatePoll),
			kernel.NewTool(c.Client, "tg_vote_poll", "Vote in a poll (options by index; empty takes the vote back)."+limit, kernel.TierWrite, c.VotePoll),
			kernel.NewTool(c.Client, "tg_send_contact", "Send a contact card with a phone number. Really sends someone's number: only when the user asked."+limit, kernel.TierWrite, c.SendContact),
			kernel.NewTool(c.Client, "tg_send_typing", "Show 'typing…' (or another activity) in a chat for about 5 seconds. Not counted toward the limit", kernel.TierWrite, c.SendTyping),
		)
	}
	return tools
}
