package tg

import (
	"fmt"
)

// Tools returns every tool the server offers, with its tier.
// The exposure filter (TG_EXPOSED_TOOLS) decides which of them are registered.
//
// nolint:lll
func (c *Client) Tools() []Tool {
	tools := []Tool{
		// Account and dialogs.
		NewTool(c, "tg_me", "Get current telegram account info", TierRead, c.GetMe),
		NewTool(c, "tg_dialogs", "Get list of telegram dialogs (chats, channels, users)", TierRead, c.GetDialogs),
		NewTool(c, "tg_dialog", "Get messages of telegram dialog. name is the dialog name from tg_dialogs: username, usr[id:hash], cht[id] or chn[id:hash]", TierRead, c.GetHistory),
		NewTool(c, "tg_send", "Save a draft message in a dialog (not sent; the user sends it)", TierWrite, c.SendDraft),
		NewTool(c, "tg_read", "Mark dialog messages as read", TierWrite, c.ReadHistory),

		// Folders and channels.
		NewTool(c, "tg_folders", "List chat folders. With folder set, list the chats explicitly added to that folder", TierRead, c.GetFolders),
		NewTool(c, "tg_folder_add", "Add dialogs (chats, channels, groups) to a chat folder. Changes the user's folder settings. With create=true, creates the folder if it does not exist", TierWrite, c.AddToFolder),
		NewTool(c, "tg_folder_remove", "Remove dialogs from a chat folder. Changes the user's folder settings. Never deletes the folder itself", TierWrite, c.RemoveFromFolder),
		NewTool(c, "tg_recommended_channels", "Channels similar to a given channel, or channels Telegram recommends for this account when channel is empty. Read-only", TierRead, c.GetRecommendedChannels),

		// Search and export.
		NewTool(c, "tg_search", "Search messages across all chats or inside one chat; filter by period, sender, chat kind and content type. Read-only", TierRead, c.Search),
		NewTool(c, "tg_search_chats", "Find public channels, groups, bots and users by name, plus matching chats the user already has. Read-only", TierRead, c.SearchChats),
		NewTool(c, "tg_export", "Export one chat's messages for a period (default last 24h) to a md, jsonl or csv file in the export folder; returns the file path. Read-only on Telegram", TierWrite, c.Export),
	}

	if c.sendPolicy.Enabled {
		tools = append(tools, NewTool(c, "tg_send_message",
			fmt.Sprintf("Send a text message from the user's account (or schedule it with schedule_at). Really sends: use only when the user asked to send. Limited to existing conversations or TG_SEND_ALLOW, max %d per hour", c.sendPolicy.MaxPerHour),
			TierWrite, c.SendMessage))
	}

	return tools
}
