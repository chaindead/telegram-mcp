package app

import (
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// botAccountTools are the tools a bot account keeps (auth --bot). Telegram
// gives bots no dialog list, history, search, contacts, drafts or folders,
// so tools built on those are left out; what remains works on chats the bot
// is in, named by @username, link or id (-100…). The tg_bot_* tools are
// always kept.
var botAccountTools = map[string]bool{
	// account
	"tg_me": true, "tg_list_accounts": true, "tg_get_full_user": true, "tg_get_bot_info": true,

	// admin
	"tg_get_participants": true, "tg_get_admins": true, "tg_get_member_admin_status": true, "tg_get_banned_users": true,
	"tg_edit_chat_title": true, "tg_edit_chat_about": true, "tg_edit_chat_photo": true, "tg_delete_chat_photo": true,
	"tg_promote_admin": true, "tg_edit_admin_rights": true, "tg_demote_admin": true,
	"tg_ban_user": true, "tg_unban_user": true, "tg_restrict_user": true, "tg_remove_user": true,
	"tg_set_default_chat_permissions": true, "tg_edit_invite_link": true, "tg_revoke_invite_link": true,
	"tg_approve_join_request": true, "tg_decline_join_request": true, "tg_delete_forum_topic": true,

	// chats
	"tg_get_full_chat": true, "tg_resolve_username": true, "tg_export_chat_invite": true,
	"tg_create_forum_topic": true, "tg_edit_forum_topic": true,

	// messaging
	"tg_send_message": true, "tg_forward_messages": true, "tg_edit_message": true,
	"tg_pin_message": true, "tg_unpin_message": true, "tg_delete_messages": true,
	"tg_send_reaction": true, "tg_remove_reaction": true, "tg_create_poll": true, "tg_send_typing": true,

	// media
	"tg_send_file": true, "tg_send_album": true, "tg_send_voice": true, "tg_send_gif": true,
	"tg_edit_message_media": true, "tg_list_upload_files": true, "tg_get_media_info": true, "tg_inspect_document": true,
	"tg_download_media": true, "tg_download_status": true, "tg_cancel_download": true,

	// bots
	"tg_set_bot_commands": true,
}

// forBotAccount keeps the tools a bot account can use.
func forBotAccount(tools []kernel.Tool) []kernel.Tool {
	out := tools[:0:0]
	for _, t := range tools {
		if botAccountTools[t.Name] || strings.HasPrefix(t.Name, "tg_bot_") {
			out = append(out, t)
		}
	}
	return out
}
