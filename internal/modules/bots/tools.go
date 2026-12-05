package bots

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the bots module. They act as a bot you own,
// through the Bot API: the account's own bot (auth --bot) or one in
// TG_BOT_TOKENS. Posts and changes go through the same send policy, access
// lists and audit log as the other tools.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	return []kernel.Tool{
		// posting
		kernel.NewTool(c.Client, "tg_bot_send_message", "Post a message as a bot you own: markdown or html formatting, inline buttons (links, copy text, Mini Apps), link preview control, forum topics. Really sends (needs TG_ALLOW_SEND)", kernel.TierWrite, c.SendMessage),
		kernel.NewTool(c.Client, "tg_bot_send_media", "Post a photo, video, GIF, audio, voice note or file as a bot, from the upload folder, a URL or a file_id, with a formatted caption and inline buttons. Really sends", kernel.TierWrite, c.SendMedia),
		kernel.NewTool(c.Client, "tg_bot_send_album", "Post 2 to 10 photos/videos (or files, or audio) as one album as a bot, with captions. Albums cannot have buttons. Really sends", kernel.TierWrite, c.SendAlbum),
		kernel.NewTool(c.Client, "tg_bot_send_poll", "Post a poll or quiz as a bot. Really sends", kernel.TierWrite, c.SendPoll),
		kernel.NewTool(c.Client, "tg_bot_edit_message", "Change the text, caption or inline buttons of a message a bot sent. Everyone sees the change", kernel.TierWrite, c.EditMessage),
		kernel.NewTool(c.Client, "tg_bot_pin_message", "Pin (or unpin) a message as a bot", kernel.TierWrite, c.PinMessage),
		kernel.NewTool(c.Client, "tg_bot_copy_messages", "Repost up to 100 messages into another chat as a bot: as copies without the author, or forwarded. Really sends", kernel.TierWrite, c.CopyMessages),
		kernel.NewTool(c.Client, "tg_bot_delete_messages", "Delete up to 100 messages for everyone as a bot", kernel.TierDestructive, c.DeleteMessages),

		// chats
		kernel.NewTool(c.Client, "tg_bot_get_chat", "A chat as a bot sees it: title, description, type, invite link, member count, and the bot's own status and admin rights there", kernel.TierRead, c.GetChat),
		kernel.NewTool(c.Client, "tg_bot_get_chat_admins", "Creator and admins of a chat with their titles and rights, as a bot sees them", kernel.TierRead, c.GetChatAdmins),
		kernel.NewTool(c.Client, "tg_bot_get_chat_member", "One member's status (creator, admin, member, restricted, left, banned) and rights, by user id", kernel.TierRead, c.GetChatMember),
		kernel.NewTool(c.Client, "tg_bot_edit_chat", "Change a group's or channel's title, description or photo as a bot. Members see the change", kernel.TierDestructive, c.EditChat),
		kernel.NewTool(c.Client, "tg_bot_create_invite_link", "Create an invite link as a bot: label, expiry, join limit, or join by request", kernel.TierWrite, c.CreateInviteLink),
		kernel.NewTool(c.Client, "tg_bot_revoke_invite_link", "Stop an invite link from working, as a bot", kernel.TierDestructive, c.RevokeInviteLink),
		kernel.NewTool(c.Client, "tg_bot_ban_member", "Ban a user from a group or channel as a bot (forever or for some hours), optionally deleting their messages", kernel.TierDestructive, c.BanMember),
		kernel.NewTool(c.Client, "tg_bot_unban_member", "Lift a ban as a bot; the user may join again (they are not added back)", kernel.TierDestructive, c.UnbanMember),
		kernel.NewTool(c.Client, "tg_bot_answer_join_request", "Approve or decline one person's request to join, as a bot", kernel.TierDestructive, c.AnswerJoinRequest),

		// the bot itself
		kernel.NewTool(c.Client, "tg_bot_get_info", "The bots this account can act as: name, descriptions, commands, whether a webhook is set", kernel.TierRead, c.GetInfo),
		kernel.NewTool(c.Client, "tg_bot_set_profile", "Change a bot's name, description or short description (per language). Its users see the change", kernel.TierDestructive, c.SetProfile),
		kernel.NewTool(c.Client, "tg_set_bot_commands", "Replace the command list of a bot you own, through the Bot API. Users of the bot see the new list", kernel.TierDestructive, c.SetBotCommands),
	}
}
