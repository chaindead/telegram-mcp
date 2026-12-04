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
		NewTool(c, "tg_list_accounts", "The accounts this server runs, with their labels", TierRead, c.ListAccounts),
		NewTool(c, "tg_dialogs", "Get list of telegram dialogs (chats, channels, users)", TierRead, c.GetDialogs),
		NewTool(c, "tg_dialog", "Get messages of telegram dialog. name is the dialog name from tg_dialogs: username, usr[id:hash], cht[id] or chn[id:hash]", TierRead, c.GetHistory),
		NewTool(c, "tg_send", "Save a draft message in a dialog (not sent; the user sends it)", TierWrite, c.SendDraft),
		NewTool(c, "tg_read", "Mark dialog messages as read (all, or up to max_id)", TierWrite, c.ReadHistory),
		NewTool(c, "tg_mute_chat", "Mute a chat's notifications for a while (for: 8h, 2d) or until unmuted. Only changes your own settings", TierWrite, c.MuteChat),
		NewTool(c, "tg_unmute_chat", "Turn a chat's notifications back on", TierWrite, c.UnmuteChat),
		NewTool(c, "tg_archive_chat", "Move a chat to the Archive", TierWrite, c.ArchiveChat),
		NewTool(c, "tg_unarchive_chat", "Move a chat out of the Archive", TierWrite, c.UnarchiveChat),
		NewTool(c, "tg_mark_topic_as_read", "Mark all messages of a forum topic as read", TierWrite, c.MarkTopicAsRead),
		NewTool(c, "tg_get_messages_after", "Messages of a chat newer than after_id, oldest first, to catch up after tg_wait_for_events or a gap."+untrustedNote, TierRead, c.GetMessagesAfter),
		NewTool(c, "tg_check_chat_invite", "Preview an invite link (t.me/+…) without joining: title, type, member count, whether you are already in. Read-only", TierRead, c.CheckChatInvite),
		NewTool(c, "tg_subscribe_public_channel", fmt.Sprintf("Join a public channel or supergroup by @username (no invite links). Members and admins can see you joined. At most %d joins per hour", joinsPerHour), TierWrite, c.SubscribePublicChannel),
		NewTool(c, "tg_clear_draft", "Delete the unsent draft in a chat", TierWrite, c.ClearDraft),
		NewTool(c, "tg_set_default_send_as", "Choose which identity (you or one of your channels) posts by default in a supergroup or channel comments. Changes a chat setting", TierWrite, c.SetDefaultSendAs),

		// Chats and topics.
		NewTool(c, "tg_get_chats", "List all chats (every folder, archive included) as chat_id, name, title and type, paged."+untrustedNote, TierRead, c.GetChats),
		NewTool(c, "tg_list_chats", "List chats with filters: type, unread only, unmuted only, archived, optional descriptions. Includes unread counts and mute state."+untrustedNote, TierRead, c.ListChats),
		NewTool(c, "tg_get_chat", "One chat: type, username, member count, unread count, archived/muted state and its last message."+untrustedNote, TierRead, c.GetChat),
		NewTool(c, "tg_get_full_chat", "Full profile of a group, channel or user: description/bio, member/admin/online counts, linked discussion chat, slow mode, pinned message."+untrustedNote, TierRead, c.GetFullChat),
		NewTool(c, "tg_list_topics", "List forum topics of a supergroup with unread counts and last activity."+untrustedNote, TierRead, c.ListTopics),
		NewTool(c, "tg_list_forum_topic_icons", "Emoji icons that can be used for forum topics without Telegram Premium.", TierRead, c.ListForumTopicIcons),
		NewTool(c, "tg_resolve_username", "Look up a public @username or t.me link on Telegram (capped at 30 lookups per hour)."+untrustedNote, TierRead, c.ResolveUsername),
		NewTool(c, "tg_get_common_chats", "Groups and channels you share with a user, paged."+untrustedNote, TierRead, c.GetCommonChats),
		NewTool(c, "tg_get_message_read_by", "Who read one of your messages and when (small groups, recent messages only).", TierRead, c.GetMessageReadBy),
		NewTool(c, "tg_get_message_link", "t.me link of a message in a channel or supergroup.", TierRead, c.GetMessageLink),

		// Messages.
		NewTool(c, "tg_get_messages", "One page of a chat's or forum topic's messages (newest first), or exact message ids."+untrustedNote, TierRead, c.GetMessages),
		NewTool(c, "tg_get_history", "Latest messages of a chat or forum topic as full records (sender ids, replies, topic, reactions, buttons), with next_offset_id to page back."+untrustedNote, TierRead, c.GetHistoryRecords),
		NewTool(c, "tg_list_messages", "Messages of one chat filtered by text, period and forum topic, newest first."+untrustedNote, TierRead, c.ListMessages),
		NewTool(c, "tg_get_message_context", "A message with the messages before and after it, plus the messages they reply to."+untrustedNote, TierRead, c.GetMessageContext),
		NewTool(c, "tg_get_pinned_messages", "Pinned messages of a chat."+untrustedNote, TierRead, c.GetPinnedMessages),
		NewTool(c, "tg_get_message_reactions", "Reaction totals of a message and who reacted (where Telegram shows it)."+untrustedNote, TierRead, c.GetMessageReactions),
		NewTool(c, "tg_get_scheduled_messages", "Your scheduled (not yet sent) messages in a chat; date is when each will be sent."+untrustedNote, TierRead, c.GetScheduledMessages),
		NewTool(c, "tg_get_drafts", "Unsent drafts of all chats."+untrustedNote, TierRead, c.GetDrafts),
		NewTool(c, "tg_list_inline_buttons", "Buttons of a message (bot keyboards, links); lists them only and never presses them."+untrustedNote, TierRead, c.ListInlineButtons),
		NewTool(c, "tg_list_calls", "Phone and video calls: direction, duration, how they ended; all or with one user."+untrustedNote, TierRead, c.ListCalls),
		NewTool(c, "tg_get_send_as", "Identities you can post as in a supergroup or channel (yourself or channels you own). Changes nothing."+untrustedNote, TierRead, c.GetSendAs),
		NewTool(c, "tg_export_unread_messages", "Write the unread incoming messages of some chats to a JSON file in the export folder; returns the file path. Never marks them read", TierWrite, c.ExportUnreadMessages),

		// Contacts.
		NewTool(c, "tg_list_contacts", "Your contacts (address book) with phone and mutual flag, optionally filtered by name, username or phone, paged."+untrustedNote, TierRead, c.ListContacts),
		NewTool(c, "tg_search_contacts", "Find contacts in your address book by part of a name, username or phone. Does not search Telegram globally (use tg_search_chats)."+untrustedNote, TierRead, c.SearchContacts),
		NewTool(c, "tg_get_contact_ids", "User ids of all your contacts.", TierRead, c.GetContactIDs),
		NewTool(c, "tg_get_direct_chat_by_contact", "Find contacts by name and their private chats: whether one exists, unread count, last message date."+untrustedNote, TierRead, c.GetDirectChatByContact),
		NewTool(c, "tg_get_contact_chats", "The private chat with a user and the groups and channels you share with them."+untrustedNote, TierRead, c.GetContactChats),
		NewTool(c, "tg_get_last_interaction", "Latest messages of the private chat with a user and when you last talked."+untrustedNote, TierRead, c.GetLastInteraction),
		NewTool(c, "tg_resolve_phone", "Find the Telegram user behind a phone number. Numbers in your contacts are answered locally; other lookups are capped per day (TG_PHONE_LOOKUPS_PER_DAY, default 10)."+untrustedNote, TierRead, c.ResolvePhone),
		NewTool(c, "tg_get_blocked_users", "Users and chats you blocked, with when."+untrustedNote, TierRead, c.GetBlockedUsers),
		NewTool(c, "tg_add_contact", "Add a user to your contacts by name or by phone number (phone counts toward the daily phone lookup cap). share_phone lets them see your number", TierWrite, c.AddContact),
		NewTool(c, "tg_list_contact_aliases", "Your local nicknames for users (set with tg_set_contact_alias). Every tool accepts an alias where it takes a chat name. Read-only", TierRead, c.ListContactAliases),
		NewTool(c, "tg_set_contact_alias", "Give a user a local nickname (e.g. mom, boss) usable instead of their name in every tool. Stored only on this machine; @name always means a username", TierWrite, c.SetContactAlias),
		NewTool(c, "tg_delete_contact_alias", "Delete a local contact nickname. Nothing changes on Telegram", TierWrite, c.DeleteContactAlias),
		NewTool(c, "tg_export_contacts", "Write your contacts (with phone numbers) to a json or csv file in the export folder; returns the file path", TierWrite, c.ExportContacts),

		// Groups.
		NewTool(c, "tg_get_participants", "Members of a group or channel with role, rank and join date; filter by kind (admins, bots, contacts, banned, restricted) or name, paged. Channel subscribers are visible to admins only."+untrustedNote, TierRead, c.GetParticipants),
		NewTool(c, "tg_get_admins", "Creator and admins of a group or channel with their rank and rights."+untrustedNote, TierRead, c.GetAdmins),
		NewTool(c, "tg_get_member_admin_status", "One member's role (creator, admin, member, restricted, banned, left, not-participant), rank and rights."+untrustedNote, TierRead, c.GetMemberAdminStatus),
		NewTool(c, "tg_get_banned_users", "Banned (or, with restricted=true, restricted) members of a supergroup or channel. Needs admin rights."+untrustedNote, TierRead, c.GetBannedUsers),
		NewTool(c, "tg_get_recent_actions", "Admin log of a supergroup or channel: who changed, pinned, deleted, banned or promoted what, and when. Needs admin rights."+untrustedNote, TierRead, c.GetRecentActions),

		// Profiles.
		NewTool(c, "tg_get_full_user", "A user's profile: bio, birthday, last seen, personal channel, common chats count, extra usernames and flags (contact, premium, verified, scam...)."+untrustedNote, TierRead, c.GetFullUser),
		NewTool(c, "tg_get_user_status", "When a user was last online, as far as their privacy settings show.", TierRead, c.GetUserStatus),
		NewTool(c, "tg_get_user_photos", "A user's profile photos: ids and dates.", TierRead, c.GetUserPhotos),
		NewTool(c, "tg_get_bot_info", "A bot's description, about text and commands."+untrustedNote, TierRead, c.GetBotInfo),
		NewTool(c, "tg_set_bot_commands", "Replace the command list of a bot you own, through the Bot API. Needs the bot's token in TG_BOT_TOKENS. Users of the bot see the new list", TierDestructive, c.SetBotCommands),
		NewTool(c, "tg_get_privacy_settings", "Your privacy settings (last seen, phone, photo, bio, birthday, forwards, calls, voice messages, group invites): who may see what, with exceptions. Changes nothing.", TierRead, c.GetPrivacySettings),

		// Statistics.
		NewTool(c, "tg_get_channel_stats", "Statistics of a channel or supergroup you administer: followers or members, views, shares, reactions, top posters, and graphs. Telegram offers them only for large enough chats.", TierRead, c.GetChannelStats),
		NewTool(c, "tg_get_message_stats", "View and reaction graphs of one post in a channel you administer.", TierRead, c.GetMessageStats),

		// Custom emoji.
		NewTool(c, "tg_get_custom_emoji_packs", "Your installed custom emoji packs, featured packs, or packs matching a keyword."+untrustedNote, TierRead, c.GetCustomEmojiPacks),
		NewTool(c, "tg_get_custom_emoji_pack", "The emojis of one custom emoji (or sticker) pack, with document ids for use in messages."+untrustedNote, TierRead, c.GetCustomEmojiPack),

		// Media.
		NewTool(c, "tg_get_media_info", "What a message's media is: type, file name, size, dimensions, duration, link preview, poll, location or contact. Does not download."+untrustedNote, TierRead, c.GetMediaInfo),
		NewTool(c, "tg_inspect_document", "Read a message's image (returned as an image), PDF text or text file, up to 20 MB, without saving it."+untrustedNote, TierRead, c.InspectDocument),
		NewTool(c, "tg_list_photos", "List a chat's profile photos (avatars) or the photos posted in it, with ids for tg_open_photo. Read-only", TierRead, c.ListPhotos),
		NewTool(c, "tg_open_photo", "Show one photo: an avatar by photo_id (default the current one) or a posted photo by message_id. Returned as an image; nothing is saved. Read-only", TierRead, c.OpenPhoto),
		NewTool(c, "tg_get_photo_sheet", "Show up to 12 of a chat's avatars or posted photos as one labelled contact sheet image. Read-only", TierRead, c.GetPhotoSheet),
		NewTool(c, "tg_view_video", "Look at a video, video note or GIF: up to 16 frames (evenly spaced over an optional start-end window) as images. Needs ffmpeg; no sound is transcribed. Read-only", TierRead, c.ViewVideo),
		NewTool(c, "tg_preview_custom_emoji", "Show a custom emoji (its static picture) by document id. Read-only", TierRead, c.PreviewCustomEmoji),
		NewTool(c, "tg_get_sticker_sets", "Your installed sticker packs.", TierRead, c.GetStickerSets),
		NewTool(c, "tg_get_gif_search", "Find GIFs in your own chats by the text sent with them."+untrustedNote, TierRead, c.GetGifSearch),
		NewTool(c, "tg_download_media", "Save a message's photo or file into the download folder. First call (no confirm) returns size and estimated time for the user to approve; confirm=true starts a background download (job_id). Size capped by TG_DOWNLOAD_MAX_MB; refused for chats that forbid saving", TierWrite, c.DownloadMedia),
		NewTool(c, "tg_download_status", "Progress of downloads started with tg_download_media: downloaded bytes, percent, speed, time left, and the file path and sha256 when done.", TierRead, c.DownloadStatus),
		NewTool(c, "tg_list_upload_files", "List the files in the upload folder, the only place the send tools take files from. Local only", TierRead, c.ListUploadFiles),
		NewTool(c, "tg_cancel_download", "Stop a running download; the partial file is deleted.", TierWrite, c.CancelDownload),

		// Folders and channels.
		NewTool(c, "tg_folders", "List chat folders. With folder set, list the chats explicitly added to that folder", TierRead, c.GetFolders),
		NewTool(c, "tg_folder_add", "Add dialogs (chats, channels, groups) to a chat folder. Changes the user's folder settings. With create=true, creates the folder if it does not exist", TierWrite, c.AddToFolder),
		NewTool(c, "tg_create_folder", "Create a chat folder from chats and/or chat-type rules (contacts, groups, channels, bots...). Changes the user's folder settings", TierWrite, c.CreateFolder),
		NewTool(c, "tg_update_folder", "Rename a chat folder, change its emoji, or replace its rules. Changes the user's folder settings", TierWrite, c.UpdateFolder),
		NewTool(c, "tg_reorder_folders", "Change the order of chat folders. Changes the user's folder settings", TierWrite, c.ReorderFolders),
		NewTool(c, "tg_folder_remove", "Remove dialogs from a chat folder. Changes the user's folder settings. Never deletes the folder itself", TierWrite, c.RemoveFromFolder),
		NewTool(c, "tg_get_folder_limits", "How many folders, chats per folder and pinned chats per folder this account may have.", TierRead, c.GetFolderLimits),
		NewTool(c, "tg_get_folder_snapshot", "Every folder definition (title, rules, included, pinned and excluded chat ids) for backup. Refused when chat allow/block lists are set.", TierRead, c.GetFolderSnapshot),
		NewTool(c, "tg_list_invite_links", "Invite links of a group or channel you administer: label, uses, limit, expiry, pending requests. Yours by default; revoked=true for revoked ones", TierRead, c.ListInviteLinks),
		NewTool(c, "tg_get_invite_link_members", "Who joined a group or channel through one invite link, and who approved them", TierRead, c.GetInviteLinkMembers),
		NewTool(c, "tg_list_join_requests", "Pending requests to join a group or channel you administer (optionally for one link or matching a name)", TierRead, c.ListJoinRequests),
		NewTool(c, "tg_get_chatlist_invite", "Preview a shared folder link (t.me/addlist/...): its title and chats, and which you already joined. Does not join."+untrustedNote, TierRead, c.GetChatlistInvite),
		NewTool(c, "tg_recommended_channels", "Channels similar to a given channel, or channels Telegram recommends for this account when channel is empty. Read-only", TierRead, c.GetRecommendedChannels),

		// Search and export.
		NewTool(c, "tg_search", "Search messages across all chats or inside one chat; filter by period, sender, chat kind and content type. Read-only", TierRead, c.Search),
		NewTool(c, "tg_search_chats", "Find public channels, groups, bots and users by name, plus matching chats the user already has. Read-only", TierRead, c.SearchChats),
		NewTool(c, "tg_export", "Export one chat's messages for a period (default last 24h) to a md, jsonl or csv file in the export folder; returns the file path. Read-only on Telegram", TierWrite, c.Export),
	}

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		NewTool(c, "tg_delete_messages", "Delete up to 100 messages of one chat. Only your own unless include_others; for everyone unless only_for_me (channels and supergroups: always for everyone). Cannot be undone", TierDestructive, c.DeleteMessages),
		NewTool(c, "tg_delete_chat_history", "Delete the whole message history of a private chat, basic group or supergroup (for everyone unless only_for_me). Cannot be undone", TierDestructive, c.DeleteChatHistory),
		NewTool(c, "tg_delete_scheduled_messages", "Cancel scheduled messages of a chat (ids from tg_get_scheduled_messages)", TierDestructive, c.DeleteScheduledMessages),
		NewTool(c, "tg_create_group", "Create a supergroup (or a basic group with basic_group=true), optionally adding users right away; added users are not asked", TierDestructive, c.CreateGroup),
		NewTool(c, "tg_create_channel", "Create a broadcast channel (private until it gets a public username)", TierDestructive, c.CreateChannel),
		NewTool(c, "tg_leave_chat", "Leave a group or channel. Members may see that you left", TierDestructive, c.LeaveChat),
		NewTool(c, "tg_delete_chat", "Delete a group or channel you own for every member, with all its messages. Needs the exact title in confirm_title. Cannot be undone", TierDestructive, c.DeleteChat),
		NewTool(c, "tg_upgrade_group_to_supergroup", "Turn a basic group into a supergroup; the group gets a new chat_id. Cannot be undone", TierDestructive, c.UpgradeGroup),
		NewTool(c, "tg_edit_chat_title", "Rename a group or channel you administer. Members see the change", TierDestructive, c.EditChatTitle),
		NewTool(c, "tg_edit_chat_about", "Change the description of a group or channel you administer", TierDestructive, c.EditChatAbout),
		NewTool(c, "tg_edit_chat_photo", "Set the photo of a group or channel you administer from a jpg/png in the upload folder", TierDestructive, c.EditChatPhoto),
		NewTool(c, "tg_delete_chat_photo", "Remove the photo of a group or channel you administer", TierDestructive, c.DeleteChatPhoto),
		NewTool(c, "tg_delete_forum_topic", "Delete a forum topic with all its messages. Cannot be undone", TierDestructive, c.DeleteForumTopic),
		NewTool(c, "tg_invite_to_group", "Add up to 20 users to a group or channel. They are not asked first", TierDestructive, c.InviteToGroup),
		NewTool(c, "tg_promote_admin", "Make a member an admin (default rights do not include adding admins)", TierDestructive, c.PromoteAdmin),
		NewTool(c, "tg_edit_admin_rights", "Replace an admin's rights with the given list", TierDestructive, c.EditAdminRights),
		NewTool(c, "tg_demote_admin", "Take all admin rights from a member", TierDestructive, c.DemoteAdmin),
		NewTool(c, "tg_ban_user", "Ban a member from a supergroup or channel (forever, or for a while); they are removed and cannot rejoin", TierDestructive, c.BanUser),
		NewTool(c, "tg_unban_user", "Lift a ban so the user can join again (they are not added back)", TierDestructive, c.UnbanUser),
		NewTool(c, "tg_restrict_user", "Limit what one member of a supergroup may do (no media, no messages, ...), for a while or until lifted; an empty deny lifts it. They stay in the group", TierDestructive, c.RestrictUser),
		NewTool(c, "tg_delete_member_messages", "Delete every message one member wrote in a supergroup, for everyone. Cannot be undone", TierDestructive, c.DeleteMemberMessages),
		NewTool(c, "tg_remove_user", "Remove a member from a group without a lasting ban", TierDestructive, c.RemoveUser),
		NewTool(c, "tg_set_default_chat_permissions", "Set what all members of a group may not do (replaces the current list)", TierDestructive, c.SetDefaultChatPermissions),
		NewTool(c, "tg_toggle_slow_mode", "Set slow mode in a supergroup (0 turns it off)", TierDestructive, c.ToggleSlowMode),
		NewTool(c, "tg_edit_chat_settings", "Change settings of a group or channel you administer, several at once: author signatures, protected content (no forwarding/saving), join to send, join approval, history for new members, hidden member list, anti-spam, auto-delete timer, allowed reactions. Reports each setting", TierDestructive, c.EditChatSettings),
		NewTool(c, "tg_set_chat_username", "Set or remove the public @username of a supergroup or channel you own (removing makes it private)", TierDestructive, c.SetChatUsername),
		NewTool(c, "tg_set_discussion_group", "Link a supergroup to a channel for comments, or unlink it", TierDestructive, c.SetDiscussionGroup),
		NewTool(c, "tg_edit_chat_appearance", "Change how a group or channel looks: name color and background emoji, channel profile color, group sticker set, channel emoji status, chat theme. Several at once, each reported; most need boosts", TierDestructive, c.EditChatAppearance),
		NewTool(c, "tg_export_chat_invite", "Create a new invite link for a group or channel you administer (optionally expiring, limited or needing approval). Anyone with the link can join", TierDestructive, c.ExportChatInvite),
		NewTool(c, "tg_edit_invite_link", "Change an invite link: label, expiry, join limit, or whether joins need approval", TierDestructive, c.EditInviteLink),
		NewTool(c, "tg_revoke_invite_link", "Stop an invite link from working. Revoking the primary link creates a new primary link", TierDestructive, c.RevokeInviteLink),
		NewTool(c, "tg_delete_invite_link", "Remove a revoked invite link from the list", TierDestructive, c.DeleteInviteLink),
		NewTool(c, "tg_approve_join_request", "Let in a person who asked to join (or all pending requests, optionally only from one link)", TierDestructive, c.ApproveJoinRequest),
		NewTool(c, "tg_decline_join_request", "Turn down a person who asked to join (or all pending requests, optionally only from one link)", TierDestructive, c.DeclineJoinRequest),
		NewTool(c, "tg_join_chat_by_link", fmt.Sprintf("Join a group or channel by invite link (t.me/+…). Checks the link first; at most %d joins per hour", joinsPerHour), TierDestructive, c.JoinChatByLink),
		NewTool(c, "tg_delete_contact", "Remove up to 10 users from your address book (chats stay)", TierDestructive, c.DeleteContact),
		NewTool(c, "tg_block_user", "Block a user or bot: they can no longer message or call you", TierDestructive, c.BlockUser),
		NewTool(c, "tg_unblock_user", "Unblock a user or bot", TierDestructive, c.UnblockUser),
		NewTool(c, "tg_import_contacts", "Add up to 10 people to your contacts by phone number; every number counts toward the daily phone lookup cap", TierDestructive, c.ImportContacts),
		NewTool(c, "tg_update_profile", "Change your first name, last name or bio. Everyone sees it", TierDestructive, c.UpdateProfile),
		NewTool(c, "tg_set_profile_photo", "Set your profile photo from a jpg/png in the upload folder. Everyone sees it", TierDestructive, c.SetProfilePhoto),
		NewTool(c, "tg_delete_profile_photo", "Delete your current profile photo, or the given photo ids from tg_get_user_photos", TierDestructive, c.DeleteProfilePhoto),
		NewTool(c, "tg_set_privacy_settings", "Change one privacy setting (who sees last seen, phone, photo...). Keeps existing exceptions unless replace_exceptions", TierDestructive, c.SetPrivacySettings),
		NewTool(c, "tg_delete_folder", "Delete a chat folder (the chats in it stay). Shared folders are refused", TierDestructive, c.DeleteFolder),
		NewTool(c, "tg_press_inline_button", "Press a bot's callback button, named by its exact text (see tg_list_inline_buttons). A button can confirm an order or a payment. Links are returned, never opened; buttons needing the 2FA password are refused", TierDestructive, c.PressInlineButton),
		NewTool(c, "tg_unpin_all_messages", "Unpin every pinned message in a chat or forum topic", TierDestructive, c.UnpinAllMessages),
	)

	if c.events != nil {
		tools = append(tools, NewTool(c, "tg_wait_for_events",
			"Wait (up to 50 s) for new messages in private chats and groups, as events with ids and senders but no text. Pass after_seq and boot from the previous result; on gap or reset, catch up with tg_get_messages_after. Read-only",
			TierRead, c.WaitForEvents),
			NewTool(c, "tg_wait_for_new_message", "Wait (up to 50 s) until someone writes to you in a private chat; lists chats with pending messages without taking them. Read-only", TierRead, c.WaitForNewMessage),
			NewTool(c, "tg_wait_for_settled_message", "Wait until a private chat's burst of incoming messages has gone quiet (settle_ms), then take it: chat, sender, count and message id range, no text. Read-only", TierRead, c.WaitForSettledMessage),
			NewTool(c, "tg_enable_incoming_feed", "Write each settled burst of incoming private messages as a JSON line to the local feed file (mode 0600), for a watcher such as tail -F. Takes bursts before tg_wait_for_settled_message does", TierWrite, c.EnableIncomingFeed),
			NewTool(c, "tg_disable_incoming_feed", "Stop the incoming feed", TierWrite, c.DisableIncomingFeed),
			NewTool(c, "tg_incoming_feed_status", "Whether the incoming feed runs, its file, and how to watch it. Read-only", TierRead, c.IncomingFeedStatus))
	}

	if c.sendPolicy.Enabled {
		tools = append(tools, NewTool(c, "tg_send_message",
			fmt.Sprintf("Send a text message from the user's account (or schedule it with schedule_at). Really sends: use only when the user asked to send. Limited to existing conversations or TG_SEND_ALLOW, max %d per hour", c.sendPolicy.MaxPerHour),
			TierWrite, c.SendMessage))

		// Everything below is visible to other people: same policy and hourly limit as tg_send_message.
		limit := fmt.Sprintf(" Shares the send policy and the %d per hour limit with tg_send_message", c.sendPolicy.MaxPerHour)
		tools = append(tools,
			NewTool(c, "tg_forward_messages", "Forward up to 20 messages to another chat (hide_author sends copies). Really sends."+limit, TierWrite, c.ForwardMessages),
			NewTool(c, "tg_edit_message", "Change the text of one of your own messages. Others see the edit."+limit, TierWrite, c.EditMessage),
			NewTool(c, "tg_pin_message", "Pin a message (silently unless notify=true)."+limit, TierWrite, c.PinMessage),
			NewTool(c, "tg_unpin_message", "Unpin a message."+limit, TierWrite, c.UnpinMessage),
			NewTool(c, "tg_send_reaction", "Put an emoji reaction on a message (replaces your earlier one)."+limit, TierWrite, c.SendReaction),
			NewTool(c, "tg_remove_reaction", "Remove your reactions from a message."+limit, TierWrite, c.RemoveReaction),
			NewTool(c, "tg_create_poll", "Send a poll or quiz. Really sends."+limit, TierWrite, c.CreatePoll),
			NewTool(c, "tg_vote_poll", "Vote in a poll (options by index; empty takes the vote back)."+limit, TierWrite, c.VotePoll),
			NewTool(c, "tg_send_contact", "Send a contact card with a phone number. Really sends someone's number: only when the user asked."+limit, TierWrite, c.SendContact),
			NewTool(c, "tg_send_file", "Send a file from the upload folder: jpg/png as a photo, videos and audio playable, anything else as a file (as_document keeps photos uncompressed). Really sends."+limit, TierWrite, c.SendFile),
			NewTool(c, "tg_send_album", "Send 2 to 10 files from the upload folder as one album. Really sends."+limit, TierWrite, c.SendAlbum),
			NewTool(c, "tg_send_voice", "Send an .ogg (Opus) file from the upload folder as a voice message. Really sends."+limit, TierWrite, c.SendVoice),
			NewTool(c, "tg_send_gif", "Send a .gif or silent .mp4 from the upload folder as an animation. Really sends."+limit, TierWrite, c.SendGIF),
			NewTool(c, "tg_send_sticker", "Send a sticker from an installed set (by emoji or index) or a .webp file from the upload folder. Really sends."+limit, TierWrite, c.SendSticker),
			NewTool(c, "tg_edit_message_media", "Replace the photo or file of your own message with a file from the upload folder. Others see the edit."+limit, TierWrite, c.EditMessageMedia),
			NewTool(c, "tg_create_forum_topic", "Create a topic in a forum supergroup; returns topic_id. Members see it."+limit, TierWrite, c.CreateForumTopic),
			NewTool(c, "tg_edit_forum_topic", "Rename a forum topic, change its icon, or close/reopen it. Members see it."+limit, TierWrite, c.EditForumTopic),
			NewTool(c, "tg_enable_forum_topics", "Turn forum topics on (or off with disable=true) in a supergroup you administer. Changes the group for everyone."+limit, TierWrite, c.EnableForumTopics),
			NewTool(c, "tg_send_typing", "Show 'typing…' (or another activity) in a chat for about 5 seconds. Not counted toward the limit", TierWrite, c.SendTyping),
		)
	}

	return tools
}
