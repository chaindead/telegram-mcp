package admin

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the admin module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_get_participants", "Members of a group or channel with role, rank and join date; filter by kind (admins, bots, contacts, banned, restricted) or name, paged. Channel subscribers are visible to admins only."+kernel.UntrustedNote, kernel.TierRead, c.GetParticipants),
		kernel.NewTool(c.Client, "tg_get_admins", "Creator and admins of a group or channel with their rank and rights."+kernel.UntrustedNote, kernel.TierRead, c.GetAdmins),
		kernel.NewTool(c.Client, "tg_get_member_admin_status", "One member's role (creator, admin, member, restricted, banned, left, not-participant), rank and rights."+kernel.UntrustedNote, kernel.TierRead, c.GetMemberAdminStatus),
		kernel.NewTool(c.Client, "tg_get_banned_users", "Banned (or, with restricted=true, restricted) members of a supergroup or channel. Needs admin rights."+kernel.UntrustedNote, kernel.TierRead, c.GetBannedUsers),
		kernel.NewTool(c.Client, "tg_get_recent_actions", "Admin log of a supergroup or channel: who changed, pinned, deleted, banned or promoted what, and when. Needs admin rights."+kernel.UntrustedNote, kernel.TierRead, c.GetRecentActions),
		kernel.NewTool(c.Client, "tg_get_channel_stats", "Statistics of a channel or supergroup you administer: followers or members, views, shares, reactions, top posters, and graphs. Telegram offers them only for large enough chats.", kernel.TierRead, c.GetChannelStats),
		kernel.NewTool(c.Client, "tg_get_message_stats", "View and reaction graphs of one post in a channel you administer.", kernel.TierRead, c.GetMessageStats),
		kernel.NewTool(c.Client, "tg_list_invite_links", "Invite links of a group or channel you administer: label, uses, limit, expiry, pending requests. Yours by default; revoked=true for revoked ones", kernel.TierRead, c.ListInviteLinks),
		kernel.NewTool(c.Client, "tg_get_invite_link_members", "Who joined a group or channel through one invite link, and who approved them", kernel.TierRead, c.GetInviteLinkMembers),
		kernel.NewTool(c.Client, "tg_list_join_requests", "Pending requests to join a group or channel you administer (optionally for one link or matching a name)", kernel.TierRead, c.ListJoinRequests),
	)

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_create_group", "Create a supergroup (or a basic group with basic_group=true), optionally adding users right away; added users are not asked", kernel.TierDestructive, c.CreateGroup),
		kernel.NewTool(c.Client, "tg_create_channel", "Create a broadcast channel (private until it gets a public username)", kernel.TierDestructive, c.CreateChannel),
		kernel.NewTool(c.Client, "tg_leave_chat", "Leave a group or channel. Members may see that you left", kernel.TierDestructive, c.LeaveChat),
		kernel.NewTool(c.Client, "tg_delete_chat", "Delete a group or channel you own for every member, with all its messages. Needs the exact title in confirm_title. Cannot be undone", kernel.TierDestructive, c.DeleteChat),
		kernel.NewTool(c.Client, "tg_upgrade_group_to_supergroup", "Turn a basic group into a supergroup; the group gets a new chat_id. Cannot be undone", kernel.TierDestructive, c.UpgradeGroup),
		kernel.NewTool(c.Client, "tg_edit_chat_title", "Rename a group or channel you administer. Members see the change", kernel.TierDestructive, c.EditChatTitle),
		kernel.NewTool(c.Client, "tg_edit_chat_about", "Change the description of a group or channel you administer", kernel.TierDestructive, c.EditChatAbout),
		kernel.NewTool(c.Client, "tg_edit_chat_photo", "Set the photo of a group or channel you administer from a jpg/png in the upload folder", kernel.TierDestructive, c.EditChatPhoto),
		kernel.NewTool(c.Client, "tg_delete_chat_photo", "Remove the photo of a group or channel you administer", kernel.TierDestructive, c.DeleteChatPhoto),
		kernel.NewTool(c.Client, "tg_delete_forum_topic", "Delete a forum topic with all its messages. Cannot be undone", kernel.TierDestructive, c.DeleteForumTopic),
		kernel.NewTool(c.Client, "tg_invite_to_group", "Add up to 20 users to a group or channel. They are not asked first", kernel.TierDestructive, c.InviteToGroup),
		kernel.NewTool(c.Client, "tg_promote_admin", "Make a member an admin (default rights do not include adding admins)", kernel.TierDestructive, c.PromoteAdmin),
		kernel.NewTool(c.Client, "tg_edit_admin_rights", "Replace an admin's rights with the given list", kernel.TierDestructive, c.EditAdminRights),
		kernel.NewTool(c.Client, "tg_demote_admin", "Take all admin rights from a member", kernel.TierDestructive, c.DemoteAdmin),
		kernel.NewTool(c.Client, "tg_ban_user", "Ban a member from a supergroup or channel (forever, or for a while); they are removed and cannot rejoin", kernel.TierDestructive, c.BanUser),
		kernel.NewTool(c.Client, "tg_unban_user", "Lift a ban so the user can join again (they are not added back)", kernel.TierDestructive, c.UnbanUser),
		kernel.NewTool(c.Client, "tg_restrict_user", "Limit what one member of a supergroup may do (no media, no messages, ...), for a while or until lifted; an empty deny lifts it. They stay in the group", kernel.TierDestructive, c.RestrictUser),
		kernel.NewTool(c.Client, "tg_delete_member_messages", "Delete every message one member wrote in a supergroup, for everyone. Cannot be undone", kernel.TierDestructive, c.DeleteMemberMessages),
		kernel.NewTool(c.Client, "tg_remove_user", "Remove a member from a group without a lasting ban", kernel.TierDestructive, c.RemoveUser),
		kernel.NewTool(c.Client, "tg_set_default_chat_permissions", "Set what all members of a group may not do (replaces the current list)", kernel.TierDestructive, c.SetDefaultChatPermissions),
		kernel.NewTool(c.Client, "tg_toggle_slow_mode", "Set slow mode in a supergroup (0 turns it off)", kernel.TierDestructive, c.ToggleSlowMode),
		kernel.NewTool(c.Client, "tg_edit_chat_settings", "Change settings of a group or channel you administer, several at once: author signatures, protected content (no forwarding/saving), join to send, join approval, history for new members, hidden member list, anti-spam, auto-delete timer, allowed reactions. Reports each setting", kernel.TierDestructive, c.EditChatSettings),
		kernel.NewTool(c.Client, "tg_set_chat_username", "Set or remove the public @username of a supergroup or channel you own (removing makes it private)", kernel.TierDestructive, c.SetChatUsername),
		kernel.NewTool(c.Client, "tg_set_discussion_group", "Link a supergroup to a channel for comments, or unlink it", kernel.TierDestructive, c.SetDiscussionGroup),
		kernel.NewTool(c.Client, "tg_edit_chat_appearance", "Change how a group or channel looks: name color and background emoji, channel profile color, group sticker set, channel emoji status, chat theme. Several at once, each reported; most need boosts", kernel.TierDestructive, c.EditChatAppearance),
		kernel.NewTool(c.Client, "tg_edit_invite_link", "Change an invite link: label, expiry, join limit, or whether joins need approval", kernel.TierDestructive, c.EditInviteLink),
		kernel.NewTool(c.Client, "tg_revoke_invite_link", "Stop an invite link from working. Revoking the primary link creates a new primary link", kernel.TierDestructive, c.RevokeInviteLink),
		kernel.NewTool(c.Client, "tg_delete_invite_link", "Remove a revoked invite link from the list", kernel.TierDestructive, c.DeleteInviteLink),
		kernel.NewTool(c.Client, "tg_approve_join_request", "Let in a person who asked to join (or all pending requests, optionally only from one link)", kernel.TierDestructive, c.ApproveJoinRequest),
		kernel.NewTool(c.Client, "tg_decline_join_request", "Turn down a person who asked to join (or all pending requests, optionally only from one link)", kernel.TierDestructive, c.DeclineJoinRequest),
	)
	return tools
}
