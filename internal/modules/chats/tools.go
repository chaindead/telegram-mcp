package chats

import (
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the chats module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_dialogs", "Get list of telegram dialogs (chats, channels, users)", kernel.TierRead, c.GetDialogs),
		kernel.NewTool(c.Client, "tg_mute_chat", "Mute a chat's notifications for a while (for: 8h, 2d) or until unmuted. Only changes your own settings", kernel.TierWrite, c.MuteChat),
		kernel.NewTool(c.Client, "tg_unmute_chat", "Turn a chat's notifications back on", kernel.TierWrite, c.UnmuteChat),
		kernel.NewTool(c.Client, "tg_archive_chat", "Move a chat to the Archive", kernel.TierWrite, c.ArchiveChat),
		kernel.NewTool(c.Client, "tg_unarchive_chat", "Move a chat out of the Archive", kernel.TierWrite, c.UnarchiveChat),
		kernel.NewTool(c.Client, "tg_mark_topic_as_read", "Mark all messages of a forum topic as read", kernel.TierWrite, c.MarkTopicAsRead),
		kernel.NewTool(c.Client, "tg_check_chat_invite", "Preview an invite link (t.me/+…) without joining: title, type, member count, whether you are already in. Read-only", kernel.TierRead, c.CheckChatInvite),
		kernel.NewTool(c.Client, "tg_subscribe_public_channel", fmt.Sprintf("Join a public channel or supergroup by @username (no invite links). Members and admins can see you joined. At most %d joins per hour", joinsPerHour), kernel.TierWrite, c.SubscribePublicChannel),
		kernel.NewTool(c.Client, "tg_get_chats", "List all chats (every folder, archive included) as chat_id, name, title and type, paged."+kernel.UntrustedNote, kernel.TierRead, c.GetChats),
		kernel.NewTool(c.Client, "tg_list_chats", "List chats with filters: type, unread only, unmuted only, archived, optional descriptions. Includes unread counts and mute state."+kernel.UntrustedNote, kernel.TierRead, c.ListChats),
		kernel.NewTool(c.Client, "tg_get_chat", "One chat: type, username, member count, unread count, archived/muted state and its last message."+kernel.UntrustedNote, kernel.TierRead, c.GetChat),
		kernel.NewTool(c.Client, "tg_get_full_chat", "Full profile of a group, channel or user: description/bio, member/admin/online counts, linked discussion chat, slow mode, pinned message."+kernel.UntrustedNote, kernel.TierRead, c.GetFullChat),
		kernel.NewTool(c.Client, "tg_list_topics", "List forum topics of a supergroup with unread counts and last activity."+kernel.UntrustedNote, kernel.TierRead, c.ListTopics),
		kernel.NewTool(c.Client, "tg_list_forum_topic_icons", "Emoji icons that can be used for forum topics without Telegram Premium.", kernel.TierRead, c.ListForumTopicIcons),
		kernel.NewTool(c.Client, "tg_resolve_username", "Look up a public @username or t.me link on Telegram (capped at 30 lookups per hour)."+kernel.UntrustedNote, kernel.TierRead, c.ResolveUsername),
		kernel.NewTool(c.Client, "tg_get_common_chats", "Groups and channels you share with a user, paged."+kernel.UntrustedNote, kernel.TierRead, c.GetCommonChats),
		kernel.NewTool(c.Client, "tg_get_message_read_by", "Who read one of your messages and when (small groups, recent messages only).", kernel.TierRead, c.GetMessageReadBy),
		kernel.NewTool(c.Client, "tg_get_message_link", "t.me link of a message in a channel or supergroup.", kernel.TierRead, c.GetMessageLink),
		kernel.NewTool(c.Client, "tg_folders", "List chat folders. With folder set, list the chats explicitly added to that folder", kernel.TierRead, c.GetFolders),
		kernel.NewTool(c.Client, "tg_folder_add", "Add dialogs (chats, channels, groups) to a chat folder. Changes the user's folder settings. With create=true, creates the folder if it does not exist", kernel.TierWrite, c.AddToFolder),
		kernel.NewTool(c.Client, "tg_create_folder", "Create a chat folder from chats and/or chat-type rules (contacts, groups, channels, bots...). Changes the user's folder settings", kernel.TierWrite, c.CreateFolder),
		kernel.NewTool(c.Client, "tg_update_folder", "Rename a chat folder, change its emoji, or replace its rules. Changes the user's folder settings", kernel.TierWrite, c.UpdateFolder),
		kernel.NewTool(c.Client, "tg_reorder_folders", "Change the order of chat folders. Changes the user's folder settings", kernel.TierWrite, c.ReorderFolders),
		kernel.NewTool(c.Client, "tg_folder_remove", "Remove dialogs from a chat folder. Changes the user's folder settings. Never deletes the folder itself", kernel.TierWrite, c.RemoveFromFolder),
		kernel.NewTool(c.Client, "tg_get_folder_limits", "How many folders, chats per folder and pinned chats per folder this account may have.", kernel.TierRead, c.GetFolderLimits),
		kernel.NewTool(c.Client, "tg_get_folder_snapshot", "Every folder definition (title, rules, included, pinned and excluded chat ids) for backup. Refused when chat allow/block lists are set.", kernel.TierRead, c.GetFolderSnapshot),
		kernel.NewTool(c.Client, "tg_get_chatlist_invite", "Preview a shared folder link (t.me/addlist/...): its title and chats, and which you already joined. Does not join."+kernel.UntrustedNote, kernel.TierRead, c.GetChatlistInvite),
		kernel.NewTool(c.Client, "tg_recommended_channels", "Channels similar to a given channel, or channels Telegram recommends for this account when channel is empty. Read-only", kernel.TierRead, c.GetRecommendedChannels),
	)

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_export_chat_invite", "Create a new invite link for a group or channel you administer (optionally expiring, limited or needing approval). Anyone with the link can join", kernel.TierDestructive, c.ExportChatInvite),
		kernel.NewTool(c.Client, "tg_join_chat_by_link", fmt.Sprintf("Join a group or channel by invite link (t.me/+…). Checks the link first; at most %d joins per hour", joinsPerHour), kernel.TierDestructive, c.JoinChatByLink),
		kernel.NewTool(c.Client, "tg_delete_folder", "Delete a chat folder (the chats in it stay). Shared folders are refused", kernel.TierDestructive, c.DeleteFolder),
	)

	if c.SendPolicy.Enabled {

		limit := fmt.Sprintf(" Shares the send policy and the %d per hour limit with tg_send_message", c.SendPolicy.MaxPerHour)
		tools = append(tools,
			kernel.NewTool(c.Client, "tg_create_forum_topic", "Create a topic in a forum supergroup; returns topic_id. Members see it."+limit, kernel.TierWrite, c.CreateForumTopic),
			kernel.NewTool(c.Client, "tg_edit_forum_topic", "Rename a forum topic, change its icon, or close/reopen it. Members see it."+limit, kernel.TierWrite, c.EditForumTopic),
			kernel.NewTool(c.Client, "tg_enable_forum_topics", "Turn forum topics on (or off with disable=true) in a supergroup you administer. Changes the group for everyone."+limit, kernel.TierWrite, c.EnableForumTopics),
		)
	}
	return tools
}
