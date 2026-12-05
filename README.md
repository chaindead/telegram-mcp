[![](https://badge.mcpx.dev?type=server 'MCP Server')](https://modelcontextprotocol.io)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

# Telegram MCP server (extended)

An [MCP](https://modelcontextprotocol.io) server that lets AI assistants (Claude, Cursor and other MCP clients) work with your Telegram account: read chats, search messages, export history, organize folders, find channels, save drafts and, when you allow it, send messages.

This is a fork of [chaindead/telegram-mcp](https://github.com/chaindead/telegram-mcp). It adds QR login, SQLite session storage, a persistent connection with rate limiting, folders, search, export, channel recommendations and guarded sending.

> [!IMPORTANT]
> The server acts as your own Telegram account. Read the [Telegram API Terms of Service](https://core.telegram.org/api/terms) before using it.
> Spam-like behaviour (mass messages, messaging strangers, joining many chats) can get an account limited or banned.
> Sending is off by default; see [Sending messages](#sending-messages).

## Table of Contents

- [Tools](#tools)
- [Dialog names](#dialog-names)
- [Safety](#safety)
- [Prompt examples](#prompt-examples)
- [Setup with Claude Desktop](#setup-with-claude-desktop)
- [Installation](#installation)
- [Configuration](#configuration)
  - [API credentials](#api-credentials)
  - [Authorization](#authorization)
  - [Session storage](#session-storage)
  - [Bot accounts](#bot-accounts)
  - [Environment variables](#environment-variables)
  - [Client configuration](#client-configuration)
  - [Sending messages](#sending-messages)
  - [JSON Schema version](#json-schema-version)
- [Development](#development)
- [License](#license)

## Tools

### Account and dialogs

| Tool | What it does |
|---|---|
| `tg_me` | Current account info |
| `tg_list_accounts` | The accounts this server runs, with their labels ([Several accounts](#several-accounts)) |
| `tg_dialogs` | List dialogs (users, bots, groups, channels), about 100 per page, optional unread-only filter |
| `tg_dialog` | Messages of one dialog, 50 per page, with message ids, senders and replies |
| `tg_read` | Mark a dialog as read, all of it or up to `max_id` |
| `tg_send` | Save a draft in a dialog. Nothing is sent: you press Send in Telegram |
| `tg_clear_draft` | Delete the draft in a dialog |
| `tg_set_default_send_as` | Choose whether you or one of your channels posts by default in a supergroup or in channel comments |

### Chats and topics

| Tool | What it does |
|---|---|
| `tg_get_chats` | All chats (every folder, archive included) as `chat_id`, name, title and type, paged |
| `tg_list_chats` | Chats filtered by type (`user`, `bot`, `group`, `channel`), unread only, unmuted only, archived; optional descriptions |
| `tg_get_chat` | One chat: type, member count, unread count, archived/muted state, last message |
| `tg_get_full_chat` | Full profile of a group, channel or user: description or bio, member/admin/online counts, linked discussion chat, slow mode |
| `tg_list_topics` | Forum topics of a supergroup with unread counts and last activity |
| `tg_list_forum_topic_icons` | Topic icons usable without Premium |
| `tg_resolve_username` | Look up a public `@username` or `t.me` link (capped at 30 per hour) |
| `tg_get_common_chats` | Groups and channels you share with a user |
| `tg_get_message_read_by` | Who read your message and when (small groups, recent messages) |
| `tg_get_message_link` | `t.me` link of a channel or supergroup message |
| `tg_mute_chat`, `tg_unmute_chat` | Mute notifications for a while (`for`: `8h`, `2d`) or until unmuted, or turn them back on |
| `tg_archive_chat`, `tg_unarchive_chat` | Move a chat into or out of the Archive |
| `tg_mark_topic_as_read` | Mark a forum topic as read |
| `tg_check_chat_invite` | Preview an invite link without joining: title, type, members, whether you are already in |
| `tg_list_invite_links` | Invite links of a group or channel you administer: label, uses, limit, expiry, pending requests |
| `tg_get_invite_link_members` | Who joined through one invite link, and who approved them |
| `tg_list_join_requests` | Pending requests to join a group or channel you administer |
| `tg_subscribe_public_channel` | Join a public channel or supergroup by `@username`; invite links are refused, at most 5 joins per hour |

`chat_id` values are marked ids (Bot API style): `-100…` for channels and supergroups, `-…` for basic groups, the plain id for users. Every tool accepts them back.

### Messages

| Tool | What it does |
|---|---|
| `tg_get_history` | Latest messages of a chat or forum topic as full records (marked chat and sender ids, replies, topic, reactions, buttons), up to 500, with `next_offset_id` to page back |
| `tg_get_messages` | One page of messages (`page`, `page_size`), or exact `message_ids` |
| `tg_list_messages` | Messages of one chat filtered by text, period and forum topic |
| `tg_get_message_context` | A message with the messages before and after it, plus the messages they reply to |
| `tg_get_pinned_messages` | Pinned messages of a chat |
| `tg_get_message_reactions` | Reaction totals and who reacted (Telegram hides the list in channels) |
| `tg_get_scheduled_messages` | Your scheduled, not yet sent messages in a chat |
| `tg_get_drafts` | Unsent drafts of all chats |
| `tg_list_inline_buttons` | Buttons of a message (bot keyboards, links). Lists them, never presses them |
| `tg_list_calls` | Phone and video calls: direction, duration, how they ended |
| `tg_get_send_as` | Identities you can post as in a supergroup or channel |

Message ids of private chats and basic groups are shared by the whole account, so a message id is only returned when it belongs to the chat that was asked for.

### Contacts

| Tool | What it does |
|---|---|
| `tg_list_contacts` | Your address book with phone and mutual flag, filtered by name, username or phone, paged |
| `tg_search_contacts` | Find contacts by part of a name, username or phone. Searches only your address book |
| `tg_get_contact_ids` | User ids of all contacts |
| `tg_get_direct_chat_by_contact` | Find contacts by name and their private chats: whether one exists, unread count, last message date |
| `tg_get_contact_chats` | The private chat with a user and the groups and channels you share |
| `tg_get_last_interaction` | Latest messages with a user and when you last talked |
| `tg_resolve_phone` | The Telegram user behind a phone number. Numbers in your contacts are answered locally; other lookups are capped at 10 per day |
| `tg_get_blocked_users` | Users and chats you blocked, with when |
| `tg_export_contacts` | Write your contacts with phone numbers to a `json` or `csv` file in the export folder |
| `tg_add_contact` | Add a user to your contacts by name, or by phone number (counts toward the daily phone lookup cap) |
| `tg_set_contact_alias` | Give a user a local nickname, such as `mom` or `boss` |
| `tg_list_contact_aliases` | Your nicknames and who they stand for |
| `tg_delete_contact_alias` | Delete a nickname |

Nicknames are stored only in the session database on your machine. Every tool accepts one wherever it takes a chat name; a nickname wins over a username written without `@`, and `@name` always means the username.

The address book is fetched at most once every 2 minutes: Telegram answers repeated downloads with FLOOD_WAIT.

### Groups

| Tool | What it does |
|---|---|
| `tg_get_participants` | Members with role, rank and join date; filter `admins`, `bots`, `contacts`, `banned`, `restricted` or by name; paged. Channel subscribers are visible to admins only |
| `tg_get_admins` | Creator and admins with rank and rights |
| `tg_get_member_admin_status` | One member's role (`creator`, `admin`, `member`, `restricted`, `banned`, `left`, `not-participant`), rank and rights |
| `tg_get_banned_users` | Banned or restricted members of a supergroup or channel (admin rights needed) |
| `tg_get_recent_actions` | Admin log: who changed, pinned, deleted, banned or promoted what. Telegram keeps the last 48 hours (admin rights needed) |

### Profiles, statistics and emoji

| Tool | What it does |
|---|---|
| `tg_get_full_user` | A user's profile: bio, birthday, last seen, personal channel, common chats count, extra usernames, flags (contact, premium, verified, scam…) |
| `tg_get_user_status` | When a user was last online, as far as their privacy settings show |
| `tg_get_user_photos` | A user's profile photos: ids and dates |
| `tg_get_bot_info` | A bot's description and commands |
| `tg_get_privacy_settings` | Your privacy settings (last seen, phone, photo, bio, birthday, forwards, calls, voice messages, group invites) with exceptions |
| `tg_get_channel_stats` | Statistics of a channel or supergroup you administer: followers or members, views, shares, reactions, top posters, graphs. Telegram offers them only for large enough chats |
| `tg_get_message_stats` | View and reaction graphs of one channel post |
| `tg_get_custom_emoji_packs` | Installed, featured or matching custom emoji packs |
| `tg_get_custom_emoji_pack` | The emojis of one pack, with document ids |

### Bots (Bot API)

These tools act as a bot you own, through the Bot API. The token comes from the account's own bot login (`auth --bot`, see [Bot accounts](#bot-accounts)) or from `TG_BOT_TOKENS`, so a user account can also post as its bots. `bot` picks the bot by @username; it can be left out when there is only one. Chats are named by @username, t.me link or id (`-100…`); a bot cannot list its chats. Nothing here reads updates or polls: the tools post and manage, they do not answer users.

| Tool | What it does |
|---|---|
| `tg_bot_send_message` | Post a message with `format: markdown` (or `html`, `markdownv2`), inline buttons, link preview control, a forum topic, silent or protected |
| `tg_bot_send_media` | Post a photo, video, GIF, audio, voice note or file from the upload folder, a URL or a `file_id`, with a formatted caption, buttons and spoiler |
| `tg_bot_send_album` | Post 2 to 10 photos and videos (or files, or audio) as one album, with captions |
| `tg_bot_send_poll` | Post a poll or quiz |
| `tg_bot_edit_message` | Change the text, caption or buttons of a message the bot sent |
| `tg_bot_pin_message` | Pin or unpin a message |
| `tg_bot_copy_messages` | Repost up to 100 messages into another chat, as copies or forwards |
| `tg_bot_delete_messages` | Delete up to 100 messages (destructive) |
| `tg_bot_get_chat` | A chat as the bot sees it: title, description, invite link, member count, and the bot's own status and rights |
| `tg_bot_get_chat_admins` | Creator and admins with their titles and rights |
| `tg_bot_get_chat_member` | One member's status and rights, by user id |
| `tg_bot_edit_chat` | Change the title, description or photo (destructive) |
| `tg_bot_create_invite_link`, `tg_bot_revoke_invite_link` | Make an invite link (label, expiry, limit, join by request), or stop one (destructive) |
| `tg_bot_ban_member`, `tg_bot_unban_member` | Ban a user for some hours or forever, optionally deleting their messages, or lift the ban (destructive) |
| `tg_bot_answer_join_request` | Approve or decline one request to join (destructive) |
| `tg_bot_get_info` | The bots you can act as: name, descriptions, commands, whether a webhook is set (host only) |
| `tg_bot_set_profile` | Change the bot's name, description or short description, per language (destructive) |
| `tg_set_bot_commands` | Replace the bot's command list (destructive) |

Buttons are rows of `{text, url}`, `{text, copy_text}`, `{text, web_app}` or `{text, callback_data}`, up to 8 in a row. Callback buttons need your bot's own backend to answer them; this server does not, so prefer links.

```json
{
  "chat": "@my_channel",
  "text": "**Spring sale**: 20% off until Sunday.\n\n> Use the code below at checkout",
  "format": "markdown",
  "buttons": [[{"text": "Open shop", "url": "https://example.com"}, {"text": "Copy code", "copy_text": "SPRING20"}]]
}
```

`format: markdown` is everyday Markdown: `**bold**`, `_italic_`, `~~strike~~`, `||spoiler||`, `` `code` ``, code blocks, `[text](https://…)`, `> quote`, `# heading` (shown bold) and `- item` (shown as •). Nothing needs escaping, unlike Telegram's own `markdownv2`. `tg_send_message` and the caption tools accept it too.

Posts, edits, pins and copies go through the same send policy as `tg_send_message`: `TG_ALLOW_SEND` must be on, they count toward `TG_SEND_MAX_PER_HOUR`, and `TG_SEND_ALLOW`, `TG_ALLOWED_CHATS` and `TG_BLOCKED_CHATS` apply. Every write is in the audit log.

### Media

| Tool | What it does |
|---|---|
| `tg_get_media_info` | What a message's media is: type, file name, size, dimensions, duration, link preview, poll, location or contact |
| `tg_inspect_document` | Read a message's image (returned as an image), PDF text or text file, up to 20 MB, without saving it |
| `tg_get_sticker_sets` | Your installed sticker packs |
| `tg_get_gif_search` | GIFs in your own chats, found by the text sent with them |
| `tg_download_media` | Save a photo or file into the download folder, in two steps (below) |
| `tg_download_status` | Progress of downloads: bytes, percent, speed, time left; path and SHA-256 when done |
| `tg_cancel_download` | Stop a download; the partial file is deleted |
| `tg_list_photos` | A chat's profile photos (avatars) or the photos posted in it, with ids |
| `tg_open_photo` | Show one photo as an image: an avatar (default the current one) or a posted photo |
| `tg_get_photo_sheet` | Up to 12 avatars or posted photos in one labelled contact sheet image |
| `tg_view_video` | Up to 16 frames of a video, video note or GIF as images (needs `ffmpeg`; no sound) |
| `tg_preview_custom_emoji` | Show a custom emoji's static picture |
| `tg_list_upload_files` | Files in the upload folder, the only place the send tools take files from |

Downloads ask first. The first `tg_download_media` call only returns the file size and an estimated download time (from the speed of your last download, or 1 MB/s before the first one). The assistant shows that to you, and starts the download with `confirm: true` once you agree. The download runs in the background: files that finish within 3 seconds are returned directly, otherwise you get a `job_id` to follow with `tg_download_status`.

Files come straight from Telegram's own servers. MTProto encrypts and authenticates every part, so no extra decryption or per-part hash check is needed (those are only for Telegram's CDN servers, which are not used). The saved file's SHA-256 is returned. Chats and messages that forbid saving content are refused, and files above `TG_DOWNLOAD_MAX_MB` (default 200) are refused before anything is downloaded.

### Folders and channels

| Tool | What it does |
|---|---|
| `tg_folders` | List chat folders with chat counts, or the chats added to one folder |
| `tg_folder_add` | Add dialogs to a folder; `create: true` creates the folder if it does not exist |
| `tg_folder_remove` | Remove dialogs from a folder. Folders are never deleted |
| `tg_create_folder` | Create a folder from chats and chat-type rules (`contacts`, `non_contacts`, `groups`, `channels`, `bots`, plus `exclude_muted`, `exclude_read`, `exclude_archived`) |
| `tg_update_folder` | Rename a folder, change its emoji, or replace its rules |
| `tg_reorder_folders` | Put folders in a new order; folders you leave out keep their order after the ones you list |
| `tg_get_folder_limits` | How many folders, chats per folder and pinned chats this account may have |
| `tg_get_folder_snapshot` | Every folder definition with marked chat ids, for backup (refused when chat lists are set) |
| `tg_get_chatlist_invite` | Preview a shared folder link (`t.me/addlist/…`) without joining |
| `tg_recommended_channels` | Channels similar to a given channel, or Telegram's recommendations for your account |

### Events (opt-in)

| Tool | What it does |
|---|---|
| `tg_wait_for_events` | Wait up to 50 s for new messages in private chats and groups. Only with `TG_EVENTS=1` |
| `tg_get_messages_after` | Messages of a chat newer than a given id, oldest first, to catch up |
| `tg_wait_for_new_message` | Wait until someone writes to you in a private chat; lists those chats without taking them |
| `tg_wait_for_settled_message` | Wait until a private chat has been quiet for `settle_ms` after a burst of messages, then take that burst (chat, sender, count, id range) |
| `tg_enable_incoming_feed`, `tg_disable_incoming_feed`, `tg_incoming_feed_status` | Write each settled burst as a JSON line to a local file (mode 0600) for a watcher such as `tail -F` |

With `TG_EVENTS=1` the server keeps its connection open and receives Telegram updates. New messages are recorded in an in-memory log of `TG_EVENT_LOG_SIZE` entries (default 2000): chat, message id, sender, whether it was yours, whether it mentions you, topic and reply. Message text is never stored, nothing is written to disk, channel posts and blocked chats are skipped, and nothing from before the server started is replayed. Each result carries `boot` and `last_seq`: pass them back to get only newer events. Bursts count only private messages from people (not bots, not your own, not Saved Messages). The feed and `tg_wait_for_settled_message` take bursts from the same queue, so whichever looks first gets each one. The feed file is `incoming_feed.jsonl` next to the session (`TG_EVENT_FEED_FILE`); it holds names and message ids, no text. `TG_EVENT_FEED=1` starts the feed with the server. When events were dropped from the log (`gap`) or the server restarted (`reset`), catch up with `tg_get_messages_after`.

### Search and export

| Tool | What it does |
|---|---|
| `tg_search` | Search messages across all chats or in one chat. Filters: period, sender, forum topic, chat kind (`users`, `groups`, `channels`), content type (`photo`, `video`, `link`, `document`, `voice`, `music`, `gif`, `pinned`, `mentions`). Paged |
| `tg_search_chats` | Find public channels, groups, bots and users by name, plus matching chats you already have |
| `tg_export` | Export one dialog for any period to a `md`, `jsonl` or `csv` file. Default period: last 24 hours; default limit: 5,000 messages (max 50,000) |
| `tg_export_unread_messages` | Write the unread incoming messages of up to 50 chats to a JSON file. Nothing is marked as read |

Times accept `YYYY-MM-DD`, `YYYY-MM-DD HH:MM` (local time), RFC3339, or a span back from now: `30m`, `24h`, `7d`, `2w`. A bare date in `until` includes the whole day.

Telegram's search matches words, not exact phrases. Searching all chats does not include Saved Messages; search them with `chat: "me"`.

### Sending (opt-in)

| Tool | What it does |
|---|---|
| `tg_send_message` | Send a text message, optionally as a reply, silently, scheduled with Telegram (`schedule_at`), or formatted (`format: markdown` or `html`) |
| `tg_forward_messages` | Forward up to 20 messages; `hide_author` sends copies without the "Forwarded from" header |
| `tg_edit_message` | Change the text of your own message |
| `tg_pin_message`, `tg_unpin_message` | Pin (silent unless `notify`) or unpin a message |
| `tg_send_reaction`, `tg_remove_reaction` | Put an emoji reaction on a message, or remove yours |
| `tg_create_poll` | Send a poll or a quiz |
| `tg_vote_poll` | Vote by option index; an empty list takes the vote back |
| `tg_send_contact` | Send a contact card with a phone number |
| `tg_send_typing` | Show "typing…" or another activity for about 5 seconds |
| `tg_create_forum_topic` | Create a topic in a forum supergroup |
| `tg_edit_forum_topic` | Rename a topic, change its icon, or close and reopen it |
| `tg_enable_forum_topics` | Turn topics on or off in a supergroup you administer |
| `tg_send_file` | Send a file from the upload folder: jpg and png as photos, video and audio playable, the rest as files; `as_document` keeps photos uncompressed. Caption can be formatted (`format: html`) and the post scheduled (`schedule_at`) |
| `tg_send_album` | Send 2 to 10 files as one album, with an optional formatted caption and `schedule_at` |
| `tg_send_voice` | Send an `.ogg` (Opus) file as a voice message |
| `tg_send_gif` | Send a `.gif` or silent `.mp4` as an animation |
| `tg_send_sticker` | Send a sticker from an installed set (by emoji or position) or a `.webp` file |
| `tg_edit_message_media` | Replace the photo or file of your own message |

A channel post with media is `tg_send_file` (or `tg_send_album`) to the channel, with a caption. `format: "html"` accepts Telegram's HTML: `<b>`, `<i>`, `<u>`, `<s>`, `<a href="…">`, `<code>`, `<pre>`, `<blockquote>`, `<tg-spoiler>`; length limits count the visible text. With `schedule_at` the post waits in the channel's Scheduled list, where it can still be edited or cancelled in the app.

Files are taken only from the upload folder (`TG_UPLOAD_DIR`, default `uploads/` next to the session file). Paths that leave it, also through symlinks, are refused, and files or albums over `TG_UPLOAD_MAX_MB` (default 50) are refused before anything is uploaded. Put a file there yourself before asking the assistant to send it.

These tools exist only when sending is enabled. Everything in this table except `tg_send_typing` counts toward the same hourly limit and recipient rules as `tg_send_message`.

### Deleting and managing chats (destructive, off by default)

| Tool | What it does |
|---|---|
| `tg_delete_messages` | Delete up to 100 messages of one chat. Only your own unless `include_others`; for everyone unless `only_for_me` (channels and supergroups always delete for everyone) |
| `tg_delete_chat_history` | Delete a whole private chat, basic group or supergroup history |
| `tg_delete_scheduled_messages` | Cancel scheduled messages |
| `tg_unpin_all_messages` | Unpin everything in a chat or forum topic |
| `tg_create_group` | Create a supergroup (optionally with topics) or a basic group, optionally adding users; added users are not asked |
| `tg_create_channel` | Create a broadcast channel |
| `tg_leave_chat` | Leave a group or channel |
| `tg_delete_chat` | Delete a group or channel you own for every member; needs the exact title typed again in `confirm_title` |
| `tg_upgrade_group_to_supergroup` | Turn a basic group into a supergroup (it gets a new `chat_id`) |
| `tg_edit_chat_title`, `tg_edit_chat_about` | Rename a group or channel, or change its description |
| `tg_edit_chat_photo`, `tg_delete_chat_photo` | Set a group or channel photo from the upload folder, or remove it |
| `tg_delete_forum_topic` | Delete a forum topic with its messages |
| `tg_invite_to_group` | Add up to 20 users to a group or channel (they are not asked) |
| `tg_promote_admin`, `tg_edit_admin_rights`, `tg_demote_admin` | Make a member admin, change their rights, or take them away. Default rights never include adding admins |
| `tg_ban_user`, `tg_unban_user` | Ban a member from a supergroup or channel (forever or for a while), or lift the ban |
| `tg_restrict_user` | Limit what one member may do (no media, no messages, ...) for a while or until lifted; they stay in the group |
| `tg_delete_member_messages` | Delete every message one member wrote in a supergroup, for everyone |
| `tg_remove_user` | Remove a member without a lasting ban |
| `tg_set_default_chat_permissions` | Set what members may not do (send media, polls, pin, invite...) |
| `tg_toggle_slow_mode` | Slow mode in a supergroup: off, 10 s up to 1 h |
| `tg_edit_chat_settings` | Several settings at once, each reported: author signatures, protected content (no forwarding or saving), join to send, join approval, history for new members, hidden member list, anti-spam, auto-delete timer, allowed reactions |
| `tg_set_chat_username` | Set or remove the public @username of a supergroup or channel (removing makes it private) |
| `tg_set_discussion_group` | Link a supergroup to a channel for comments, or unlink it |
| `tg_edit_chat_appearance` | Name color and background emoji, channel profile color, group sticker set, channel emoji status, chat theme (most need boosts) |
| `tg_export_chat_invite` | Create a new invite link (optionally expiring, limited to N people, or needing approval) |
| `tg_edit_invite_link` | Change a link's label, expiry, join limit, or whether joins need approval |
| `tg_revoke_invite_link` | Stop a link from working (revoking the primary link creates a new one) |
| `tg_delete_invite_link` | Remove a revoked link from the list |
| `tg_approve_join_request` / `tg_decline_join_request` | Let in or turn down one person, or every pending request (optionally only from one link) |
| `tg_delete_contact` | Remove up to 10 users from your address book (chats stay) |
| `tg_block_user`, `tg_unblock_user` | Block or unblock a user or bot |
| `tg_import_contacts` | Add up to 10 people by phone number in one request; each number counts toward the daily phone lookup cap |
| `tg_update_profile` | Change your first name, last name or bio |
| `tg_set_profile_photo`, `tg_delete_profile_photo` | Set your profile photo from the upload folder, or delete the current one (or given ids) |
| `tg_set_privacy_settings` | Change one privacy setting: who by default (`everybody`, `contacts`, `nobody`) plus user or group exceptions. Existing exceptions are kept unless `replace_exceptions` |
| `tg_delete_folder` | Delete a chat folder; its chats stay. Shared folders are refused |
| `tg_press_inline_button` | Press a bot's callback button, named by its exact text. Links are returned, never opened; buttons that need your 2FA password are refused |
| `tg_join_chat_by_link` | Join by an invite link (`t.me/+…`); checks the link first and counts toward the 5 joins per hour |

These tools exist only when named in `TG_EXPOSED_TOOLS` (for example `default+delete_messages`), and every call needs `confirm: true`. `tg_delete_messages` first checks that each id really is a message of that chat: in private chats and basic groups Telegram numbers messages per account, so an id from another chat is never deleted. The result lists ids that were not found and ids skipped because someone else wrote them.

## Dialog names

Tools address dialogs by the `name` returned from `tg_dialogs`:

| Form | Used for |
|---|---|
| `username` or `@username` | Users, bots, groups and channels with a public username |
| `usr[id:access_hash]` | Users without a username |
| `cht[id]` | Basic groups |
| `chn[id:access_hash]` | Channels and supergroups without a username |
| `me` | Saved Messages |
| `-100<id>`, `-<id>`, `<id>` | Channel/supergroup, basic group, user by numeric id (Bot API style); users and channels must already be known from `tg_dialogs` |
| `t.me/<username>`, `t.me/c/<id>` | Links to a chat or a message in it |

## Safety

### Tool tiers

Every tool has a tier:

| Tier | Meaning | Offered by default |
|---|---|---|
| `read` | Only reads | Yes |
| `write` | Changes something reversible or low impact (drafts, mark as read, folders, export files, sending with limits) | Yes |
| `destructive` | Hard to undo or affects other people | No: only when named in `TG_EXPOSED_TOOLS`, and every call needs `confirm: true` |

The tier is also sent to the client as MCP tool annotations: `readOnlyHint` for read tools, `destructiveHint` true or false for the others, plus a `title`. Clients that support them can, for example, allow read tools without asking and always ask before destructive ones.

`TG_EXPOSED_TOOLS` chooses what the server offers. It follows chigwell/telegram-mcp's `TELEGRAM_EXPOSED_TOOLS`: a base, then `+` to add and `-` to remove tools (removal wins). Names work with or without the `tg_` prefix.

```bash
TG_EXPOSED_TOOLS=default                    # read + write (the default)
TG_EXPOSED_TOOLS=read-only                  # read tools only
TG_EXPOSED_TOOLS=read-only+send,folder_add  # read tools plus two write tools
TG_EXPOSED_TOOLS=default-export             # everything by default except tg_export
TG_EXPOSED_TOOLS=default+delete_messages    # default plus one destructive tool
TG_EXPOSED_TOOLS=all                        # includes destructive tools
```

### Chat lists

- `TG_BLOCKED_CHATS`: chats every tool refuses; they are also hidden from listings and search results.
- `TG_ALLOWED_CHATS`: when set, write and destructive tools only work in these chats. Read tools are not limited. An entry `chat#12` allows writes only in topic 12 of that forum: a write must name the topic (`topic_id`) or reply to or act on messages in it; tools that cannot name a topic (chat settings, forwarding into the chat, writes to General) are refused there. List the chat without `#` to allow all of it.

Both take comma-separated names in any form from [Dialog names](#dialog-names). A name that cannot be resolved makes every call fail until it is fixed, so a typo never silently lifts a restriction.

### Audit log

Every `write` and `destructive` call, including refused ones, is recorded in the `audit_log` table of the SQLite session: time, tool, tier, target chat, success or error, and a hash of the arguments. Message text is never stored.

### Other protections

- **One connection.** The server keeps one MTProto connection open instead of reconnecting on every call, and reconnects if it drops.
- **Rate limits.** Requests are limited to 2 per second; file parts (downloads and uploads) have their own limit of 5 per second, so a transfer does not slow other tools. A FLOOD_WAIT of up to 5 seconds is waited out once; longer ones are returned as an error instead of retried.
- **Fewer lookups.** Access hashes, usernames and titles are cached in the session database, so known usernames are not resolved again. Lookups that do reach Telegram are capped at 30 per hour (Telegram strictly limits username resolution).
- **Drafts by default.** `tg_send` only saves drafts. Real sending needs `TG_ALLOW_SEND=1` and has its own limits.
- **Phone lookups are capped.** Telegram watches phone lookups closely. `tg_resolve_phone` answers numbers in your contacts locally; other lookups are spaced 30 seconds apart and capped at `TG_PHONE_LOOKUPS_PER_DAY` (default 10) per 24 hours. The count is kept in the session database, so restarts do not reset it.
- **Uploads come from one folder.** The send tools only read files inside the upload folder, never the rest of the disk.
- **Exports stay in one folder.** `tg_export`, `tg_export_unread_messages` and `tg_export_contacts` only write plain file names inside the export folder.
- **Read-only self-test.** `telegram-mcp --dry` only reads: it never saves drafts or marks chats as read.
- **Recognizable session.** The login shows as "telegram-mcp" on your OS in Telegram's Settings → Devices.

## Prompt examples

- "Summarize my unread Telegram messages and draft replies where needed"
- "Which chats have questions I haven't answered?"
- "Find messages about invoices from the last 2 weeks"
- "Export the last 7 days of @channel to markdown"
- "Find channels similar to @channel and add the 5 biggest to my Research folder"
- "Show the chats in my Work folder"
- "Find public channels about SEO"
- "Schedule 'Standup in 10 minutes' in my team chat for tomorrow 09:50" (needs sending enabled)

## Setup with Claude Desktop

A step-by-step setup for [Claude Desktop](https://claude.ai/download) on macOS or Windows. It takes about ten minutes. Each step links to the detailed section further down.

### 1. Build the server

You need [Go](https://go.dev/dl/) 1.24 or later and git.

macOS:

```bash
git clone https://github.com/ob192/telegram-mcp-extended.git
cd telegram-mcp-extended
go build -o telegram-mcp .
mkdir -p ~/.telegram-mcp
mv telegram-mcp ~/.telegram-mcp/
```

Windows (PowerShell):

```powershell
git clone https://github.com/ob192/telegram-mcp-extended.git
cd telegram-mcp-extended
go build -o telegram-mcp.exe .
New-Item -ItemType Directory -Force "$env:USERPROFILE\.telegram-mcp"
Move-Item telegram-mcp.exe "$env:USERPROFILE\.telegram-mcp\"
```

The binary now sits next to where the session will live. Any other folder works too; you only need its full path.

### 2. Get your API credentials

Log in at [my.telegram.org/apps](https://my.telegram.org/apps) and create an application (any name and short name). Copy the **API ID** (a number) and the **API hash**. Treat both like a password: they let a program act as your account.

### 3. Log in once from a terminal

macOS:

```bash
export TG_APP_ID=<your-api-id>
export TG_API_HASH=<your-api-hash>
export TG_SESSION_PATH=$HOME/.telegram-mcp/session.db
~/.telegram-mcp/telegram-mcp auth --qr
```

Windows (PowerShell):

```powershell
$env:TG_APP_ID = "<your-api-id>"
$env:TG_API_HASH = "<your-api-hash>"
$env:TG_SESSION_PATH = "$env:USERPROFILE\.telegram-mcp\session.db"
& "$env:USERPROFILE\.telegram-mcp\telegram-mcp.exe" auth --qr
```

Scan the QR code with Telegram on your phone: **Settings → Devices → Link Desktop Device**. If you have a 2FA password, the terminal asks for it. The session is saved in `session.db`; the `.db` ending stores it in SQLite, which also keeps the caches and limits across restarts. See [Authorization](#authorization) for logging in with a phone code instead.

Check that it works (read-only), in the same terminal:

```bash
~/.telegram-mcp/telegram-mcp --dry
```

```powershell
& "$env:USERPROFILE\.telegram-mcp\telegram-mcp.exe" --dry
```

It prints your account and unread chats. Nothing is sent or marked as read.

### 4. Add the server to Claude Desktop

In Claude Desktop open **Settings → Developer → Edit Config**. This opens `claude_desktop_config.json`:

- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

Add the `telegram` entry under `mcpServers` (keep any servers already there).

macOS:

```json
{
  "mcpServers": {
    "telegram": {
      "command": "/Users/<you>/.telegram-mcp/telegram-mcp",
      "env": {
        "TG_APP_ID": "<your-api-id>",
        "TG_API_HASH": "<your-api-hash>",
        "TG_SESSION_PATH": "/Users/<you>/.telegram-mcp/session.db",
        "HOME": "/Users/<you>"
      }
    }
  }
}
```

Windows (backslashes are doubled in JSON):

```json
{
  "mcpServers": {
    "telegram": {
      "command": "C:\\Users\\<you>\\.telegram-mcp\\telegram-mcp.exe",
      "env": {
        "TG_APP_ID": "<your-api-id>",
        "TG_API_HASH": "<your-api-hash>",
        "TG_SESSION_PATH": "C:\\Users\\<you>\\.telegram-mcp\\session.db",
        "USERPROFILE": "C:\\Users\\<you>"
      }
    }
  }
}
```

Use full paths everywhere: the config is not a shell, so `~` and `$HOME` are not expanded. `HOME` (macOS) or `USERPROFILE` (Windows) must be set because Claude Desktop starts servers with a minimal environment, and the server needs the home folder to start. `TG_SESSION_PATH` must be the same path you used for `auth`.

### 5. Restart and try it

Quit Claude Desktop completely (macOS: **Claude → Quit**, Windows: right-click the tray icon → **Quit**) and open it again. The tools menu in the chat box should list **telegram**. Try:

- "Show my unread Telegram chats."
- "Summarize what was said in <chat> today."
- "Find the message where <person> sent the address."

Claude asks before it uses a tool for the first time; you can allow it once or always.

### 6. Optional: turn on more

The default setup reads, saves drafts, marks chats as read, manages folders and writes export files. Nothing is sent from your account. Add these to `env` when you want more:

| Setting | What it turns on |
|---|---|
| `"TG_ALLOW_SEND": "1"` | Real sending: messages, files, reactions, polls and other things people see, with the limits in [Sending messages](#sending-messages) |
| `"TG_EXPOSED_TOOLS": "default+delete_messages"` | One destructive tool on top of the default set; `all` turns on every tool. Each destructive call still needs `confirm: true` ([Tool tiers](#tool-tiers)) |
| `"TG_BLOCKED_CHATS": "<name>,<name>"` | Chats no tool may read or touch ([Chat lists](#chat-lists)) |
| `"TG_EVENTS": "1"` | Waiting for new messages ([Events](#events-opt-in)) |

Files you want Claude to send go in `uploads` next to the session (`~/.telegram-mcp/uploads`); downloads and exports land in `downloads` and `exports` there. `tg_view_video` needs [ffmpeg](https://ffmpeg.org/download.html) on the `PATH` Claude Desktop sees.

### 7. Optional: a second account

Log the second account (for example a business number) into the same session database under its own label, then restart Claude Desktop:

```bash
telegram-mcp auth --account business --qr
```

The same server now runs both accounts; see [Several accounts](#several-accounts) for how tools pick one and how to give each account its own settings.

### Troubleshooting

- **telegram does not appear:** the JSON is invalid (a missing comma or a single backslash on Windows) or Claude Desktop was not fully restarted.
- **The server fails to start:** open **Settings → Developer**, select **telegram** and read its log, or the files in `~/Library/Logs/Claude/` (macOS) or `%APPDATA%\Claude\logs\` (Windows). "Failed to get home dir" means `HOME`/`USERPROFILE` is missing; "session file not found" means `TG_SESSION_PATH` differs from the path used for `auth`.
- **"session is not authorized":** run step 3 again with the same `TG_SESSION_PATH`, adding `--new`.
- **Your session shows up in Telegram as "telegram-mcp"** under **Settings → Devices**; ending it there logs the server out.

## Installation

The extended tools are not in the upstream Homebrew, npm or release builds. Build from source.

Requirements: Go 1.24 or later.

```bash
git clone https://github.com/ob192/telegram-mcp-extended.git
cd telegram-mcp-extended
go build -o telegram-mcp .
```

Move `telegram-mcp` to a directory in your `PATH`, or use its full path in the client configuration.

## Configuration

### API credentials

Create an application at [my.telegram.org/apps](https://my.telegram.org/apps) to get an **API ID** and **API hash**.

Keep them private: pass them as environment variables or in your MCP client config, never commit them. A local `.env` file is ignored by git in this repository.

```bash
export TG_APP_ID=<your-api-id>
export TG_API_HASH=<your-api-hash>
```

### Authorization

**QR code (recommended):**

```bash
telegram-mcp auth --qr
```

A QR code is printed in the terminal (and saved as `login-qr.png` next to the session). In Telegram on your phone open **Settings → Devices → Link Desktop Device** and scan it. A new code appears if it expires. If your account has a 2FA password, the terminal asks for it with hidden input and gives three tries.

**Phone code:**

```bash
telegram-mcp auth --phone <your-phone-number>
```

Enter the code Telegram sends you (in the Telegram app on another device, or by SMS). If the account has a 2FA password, the terminal then asks for it with hidden input and gives three tries. `--password <2fa-password>` also works, but leaves the password in your shell history.

Add `--new` to either command to replace an existing session. With a SQLite database, `--new` removes only that account's session and data; other accounts stay.

The command never prints your API credentials or phone number.

### Session storage

The session is stored at `~/.telegram-mcp/session.json` by default. Use a path ending in `.db`, `.sqlite` or `.sqlite3` to store it in SQLite instead:

```bash
export TG_SESSION_PATH=~/.telegram-mcp/session.db
```

With SQLite, the same database also keeps the peer cache and the send log, so both survive restarts. Use the same `TG_SESSION_PATH` for `auth` and for the server.

### Several accounts

One SQLite session database can hold several accounts. Each account is a row of the `sessions` table under a label, and the other tables (peer cache, send log, audit log, phone lookups, aliases) keep their rows per account, because access hashes and limits belong to one account.

```bash
telegram-mcp auth --account main --qr        # first account
telegram-mcp auth --account business --qr    # second account, same database
telegram-mcp accounts                        # list labels
telegram-mcp accounts rename default main    # rename (moves its data too)
telegram-mcp accounts remove business --yes  # delete one account's session and data
```

Labels use a-z, 0-9, `_` and `-`. An account logged in before labels existed is called `default`.

With more than one account the server runs all of them (or only those in `TG_ACCOUNTS`), and every tool gets an `account` argument:

- read tools use `TG_ACCOUNT` (default `default`) when `account` is empty;
- write and destructive tools refuse to run until `account` is named, so nothing is sent from the wrong number by accident;
- `tg_list_accounts` lists every account with its label.

Any of these settings can be set per account by adding `_<LABEL>` (upper case, `-` as `_`): `TG_ALLOW_SEND`, `TG_SEND_ALLOW`, `TG_SEND_MAX_PER_HOUR`, `TG_PHONE_LOOKUPS_PER_DAY`, `TG_ALLOWED_CHATS`, `TG_BLOCKED_CHATS`, `TG_EVENTS`, `TG_EVENT_FEED`. For example, sending only from the business number:

```json
"env": {
  "TG_SESSION_PATH": "/Users/<you>/.telegram-mcp/session.db",
  "TG_ACCOUNT": "main",
  "TG_ALLOW_SEND_BUSINESS": "1"
}
```

A tool that exists for one account only (such as `tg_send_message` above) says so in its description and refuses the other accounts. Downloads and exports go to a subfolder per account; uploads are shared.

The first time this version opens a database from before accounts, it moves the tables to the new layout (old rows go to `default`) and first saves a copy as `session.db.before-accounts` next to it.

### Bot accounts

An account can be a bot instead of a person. Make the bot with @BotFather, add it to your channel or group as an admin, then log it in under its own label (bot accounts need a SQLite session database):

```bash
export TG_SESSION_PATH=~/.telegram-mcp/session.db
telegram-mcp auth --account shop --bot      # asks for the token, hidden
telegram-mcp accounts                       # shop (bot @shop_bot)
```

`--bot-token <token>` or `TG_LOGIN_BOT_TOKEN` logs in without the prompt (a flag stays in the shell history). The token is kept next to the session in the same database (mode 0600), so the account's `tg_bot_*` tools use it without `TG_BOT_TOKENS`; `accounts remove` deletes it with the session.

A bot account runs next to your other accounts with the same settings and the `account` argument. It gets only the tools a bot may use: posting, editing, pinning, forwarding and deleting (`tg_send_message`, `tg_send_file`, `tg_send_album`, `tg_edit_message`…), managing members, admins, invite links, join requests and topics (`tg_ban_user`, `tg_promote_admin`, `tg_edit_chat_title`…), profiles and downloads, plus all `tg_bot_*` tools. Telegram gives bots no dialog list, history, search, contacts, drafts or folders, so those tools are left out. A bot names chats by @username, link or id (`-100…`); it does not need them in a cache. `TG_EVENTS` is ignored for bots, and `tg_send_message` checks that the bot may post in the chat instead of looking for an existing dialog.

Sending stays off until it is turned on for the bot, for example `TG_ALLOW_SEND_SHOP=1`. To post as a bot from your own account instead, put its token in `TG_BOT_TOKENS` and use the `tg_bot_*` tools with `bot: "@shop_bot"`.

### Environment variables

Every variable has a matching command-line flag.

| Variable | Flag | Default | Purpose |
|---|---|---|---|
| `TG_APP_ID` | `--app-id` | required | Telegram API ID |
| `TG_API_HASH` | `--api-hash` | required | Telegram API hash |
| `TG_SESSION_PATH` | `--session` | `~/.telegram-mcp/session.json` | Session file; `.db`/`.sqlite` uses SQLite |
| `TG_ACCOUNT` | `--account` | `default` | Account `auth` logs in, and the account read tools use when none is named |
| `TG_ACCOUNTS` | `--accounts` | all | Only run these accounts of the session database |
| `TG_BOT_TOKENS` | `--bot-tokens` | empty | Bot API tokens of bots you own (from @BotFather), for the `tg_bot_*` tools. The server finds each bot by its username; tokens are never shown or logged. Not needed for a bot account's own bot |
| `TG_LOGIN_BOT_TOKEN` | `auth --bot-token` | empty | Token `auth` logs a bot account in with, without asking |
| `TG_EXPORT_DIR` | `--export-dir` | `exports/` next to the session | Folder for `tg_export`, `tg_export_unread_messages` and `tg_export_contacts` files |
| `TG_ALLOW_SEND` | `--allow-send` | off | Enable `tg_send_message` |
| `TG_SEND_ALLOW` | `--send-allow` | empty | Comma-separated dialog names sending is limited to |
| `TG_SEND_MAX_PER_HOUR` | `--send-max-per-hour` | `20` | Messages sent per rolling hour |
| `TG_DOWNLOAD_DIR` | `--download-dir` | `downloads/` next to the session | Folder for `tg_download_media` files |
| `TG_DOWNLOAD_MAX_MB` | `--download-max-mb` | `200` | Largest file `tg_download_media` saves |
| `TG_UPLOAD_DIR` | `--upload-dir` | `uploads/` next to the session file | The only folder the send tools take files from |
| `TG_UPLOAD_MAX_MB` | `--upload-max-mb` | `50` | Largest file or album the send tools upload |
| `TG_EVENTS` | `--events` | off | Keep the connection open and record new messages for `tg_wait_for_events` |
| `TG_EVENT_LOG_SIZE` | `--event-log-size` | `2000` | How many recent events are kept in memory |
| `TG_EVENT_FEED_FILE` | `--event-feed-file` | `incoming_feed.jsonl` next to the session file | Where the incoming feed writes |
| `TG_EVENT_FEED` | `--event-feed` | off | Start the incoming feed with the server |
| `TG_PHONE_LOOKUPS_PER_DAY` | `--phone-lookups-per-day` | `10` | `tg_resolve_phone` lookups per rolling 24 hours, kept across restarts (`0` disables them) |
| `TG_EXPOSED_TOOLS` | `--exposed-tools` | `default` | Which tools are offered, see [Tool tiers](#tool-tiers) |
| `TG_ALLOWED_CHATS` | `--allowed-chats` | empty | Write and destructive tools only work in these chats; `chat#12` limits a forum to topic 12 |
| `TG_BLOCKED_CHATS` | `--blocked-chats` | empty | Chats every tool refuses and listings hide |
| `TG_SCHEMA_VERSION` | `--schema-version` | Draft 2020-12 | JSON Schema version of tool definitions |
| `TG_DEBUG_LOG` | | | Write logs to this file |

### Client configuration

**Claude Code:**

```bash
claude mcp add telegram \
  -e TG_APP_ID=<your-api-id> \
  -e TG_API_HASH=<your-api-hash> \
  -e TG_SESSION_PATH=<path-to>/session.db \
  -- <path-to>/telegram-mcp
```

**Claude Desktop:** see [Setup with Claude Desktop](#setup-with-claude-desktop).

**Cursor:**

```json
{
  "mcpServers": {
    "telegram": {
      "command": "<path-to>/telegram-mcp",
      "env": {
        "TG_APP_ID": "<your-api-id>",
        "TG_API_HASH": "<your-api-hash>",
        "TG_SESSION_PATH": "<path-to>/session.db"
      }
    }
  }
}
```

### Sending messages

`tg_send_message` and the other tools in [Sending](#sending-opt-in) exist only when `TG_ALLOW_SEND=1`. Even then they refuse before contacting Telegram unless the recipient is allowed:

- With `TG_SEND_ALLOW` set (for example `me,my_channel,usr[123:456]`), only those dialogs.
- Without it: people you already have messages with, groups you are a member of, and channels you own or can post in as an admin.

Limits, kept in the SQLite send log:

- at least 3 seconds between actions,
- at most `TG_SEND_MAX_PER_HOUR` actions per hour (default 20); messages, files, forwards, edits, topic changes, pins, reactions, polls, votes and contact cards all count,
- the same text to at most 2 different chats per hour.

The server never pays for messages, so it cannot reach users who charge Stars for incoming messages.

### JSON Schema version

Some MCP clients (e.g. VS Code) do not support JSON Schema Draft 2020-12 and reject tools that use it. Override the version with `--schema-version` or `TG_SCHEMA_VERSION`:

| Version | URL |
|---------|-----|
| Draft-07 (recommended for VS Code) | `https://json-schema.org/draft-07/schema#` |
| Draft 2020-12 (default) | `https://json-schema.org/draft/2020-12/schema` |

## Development

```bash
go vet ./...
go test ./...
```

The code is split into modules (chats, messaging, contacts, media...) on a shared kernel; modules talk over an event bus. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

Unit tests do not contact Telegram. To check a session against the live API read-only, run `telegram-mcp --dry`; set `TG_TEST_USERNAME` to also read one dialog.

## License

MIT. Based on [chaindead/telegram-mcp](https://github.com/chaindead/telegram-mcp) (MIT). The tool set is a Go port of [chigwell/telegram-mcp](https://github.com/chigwell/telegram-mcp) (Apache-2.0). See [NOTICE](NOTICE).
