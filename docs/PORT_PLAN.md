# Plan: port chigwell/telegram-mcp to Go

Status: in progress. Done: phase 0 (safety layer), phase 1.1 (chats & topics read tools), phase 1.2 (message read tools), phase 1.3 (contacts read tools), phase 1.4 (group read tools), phase 1.5 (profile, stats, emoji and folder read tools), phase 1.6 (media read tools and downloads), phase 2.1 (messaging write tools), phase 2.2 (media sending), phase 2.3 (chat and topic tools), phase 2.4 (folder and contact tools). Phase 2 is complete. Phase 3.1 (message delete tools) 3.2a (chat create, leave and edit tools) 3.2b (member and admin tools) 3.2c (invite links) 3.3 (contact tools) 3.4 (profile and privacy tools), 3.5 (delete folder) and 3.6 (press inline button) are done. Phase 3 is complete. Phase 4 (events) is done. Phase 5.2 (photo and video previews) is done; voice transcription was dropped on the owner's call; multi-account and the HTTP transport are postponed. The port is complete for local use. Phase 1 is complete. Tool tiers marked *draft* are confirmed against the per-tool spec before each phase starts.

Mapped to existing tools instead of duplicated: `search_public_chats` → `tg_search_chats`, `get_me` → `tg_me`, `search_messages` and `search_global` → `tg_search` (now with `topic_id`), `export_chat_history` → `tg_export`, `list_folders` and `get_folder` → `tg_folders` (all these names work in `TG_EXPOSED_TOOLS`).

## Goal

Reach feature parity with [chigwell/telegram-mcp](https://github.com/chigwell/telegram-mcp) (157 tools, Python/Telethon, Apache-2.0) in this Go server (gotd/td), one feature at a time, without putting the account at risk.

Scope of this plan: all plain-Telegram tools (about 140). Extras that need non-Telegram dependencies come last and are optional: voice transcription (Whisper/OpenAI/Groq), multi-account, HTTP transport and webhooks, photo/video previews (ffmpeg, image processing).

Already done in Go (13 tools): account info, dialogs, history, mark read, drafts, sending with limits, search (global, in chat, public chats), export, folders (list/add/remove), recommended channels.

## Safety rules (apply to every phase)

1. **Three tiers per tool**
   - `read`: only reads.
   - `write`: changes something but is reversible or low impact (send, forward, react, pin, drafts, mute, archive, folders add/remove, topics create/edit).
   - `destructive`: hard to undo or affects other people (delete messages or history, ban/kick, promote/demote, block, leave, delete folder or topic, profile and privacy changes, import contacts, invite links).
2. **Default exposure: `read` + `write`.** `destructive` tools are hidden unless named in `TG_EXPOSED_TOOLS` (grammar compatible with chigwell: `read-only`, `all`, `default`, `+name,...`, `-name,...`).
3. **Destructive tools need `confirm: true`** in the call, so a model cannot trigger them by accident.
4. **Chat allow/block list** (`TG_ALLOWED_CHATS`, `TG_BLOCKED_CHATS`): blocked chats are invisible to every tool; with an allow list, writes and destructive tools only work inside it.
5. **Audit log** in SQLite for every `write` and `destructive` call: time, tool, target chat, result, argument hash (no message text).
6. **Rate limits:** the existing 2 req/s + FLOOD_WAIT policy for everything, plus per-tool caps for lookups Telegram watches closely (resolve username/phone, join, invite, add contact).
7. **Existing send policy stays:** recipient checks, 3 s gap, 20/hour, same text to at most 2 chats.
8. **No personal data in the repo:** tests use fake IDs; diffs are grepped before every push.

## Testing rules

| Tier | Unit tests | Live test on the main account |
|---|---|---|
| `read` | `tgmock`: request built correctly, response mapped correctly | Yes, read-only, counts only in logs |
| `write` | `tgmock` | Only in Saved Messages and a private sandbox group + channel you create; each batch asked first |
| `destructive` | `tgmock`, plus refusal tests (hidden by default, no `confirm`, outside allow list) | Only inside the sandbox, only on items the test created, only after you approve the batch. Ban/kick/promote need a second account in the sandbox, or stay unit-tested only |

Every feature PR: `go vet`, all tests, `--dry` read-only check, then live checks as above.

## Phases

Each phase is one or more PRs (conventional commits, one topic per PR, rebase merge).

### Phase 0: foundation (no new Telegram features)
- Tool registry with tier, exposure filter (`TG_EXPOSED_TOOLS`), `confirm` gate, allow/block list, audit log.
- Chat reference resolver compatible with chigwell: numeric IDs (incl. `-100…`), `@username`, `t.me/...` links, our `usr[]/cht[]/chn[]` names, `me`.
- Tool naming: every tool keeps the `tg_` prefix (e.g. `tg_get_participants`). `TG_EXPOSED_TOOLS` accepts names with or without it, so chigwell-style lists still work.
- `tgmock` test harness and fixtures.
- Updates support behind a flag (needed later for events): `NoUpdates` off, gotd `updates` manager with state in SQLite.

### Phase 1: read tools (about 70, *draft*)
1. Chats & topics: `get_chats`, `list_chats`, `get_chat`, `get_full_chat`, `list_topics`, `list_forum_topic_icons`, `resolve_username`, `search_public_chats`, `get_common_chats`, `get_message_read_by`, `get_message_link`.
2. Messages: `get_messages`, `list_messages`, `get_history`, `get_message_context`, `get_pinned_messages`, `search_messages`, `search_global`, `get_message_reactions`, `get_scheduled_messages`, `get_drafts`, `list_inline_buttons`, `list_calls`, `get_send_as`, `export_unread_messages`, `export_chat_history`.
3. Contacts: `list_contacts`, `search_contacts`, `get_contact_ids`, `get_direct_chat_by_contact`, `get_contact_chats`, `get_last_interaction`, `resolve_phone`, `export_contacts`, `get_blocked_users`. `list_contact_aliases` moves to 2.4 with the alias store it reads. `search_contacts` searches only the address book (global search is `tg_search_chats`); `export_contacts` writes a file (tier `write`); `resolve_phone` answers contacts locally and is capped per day (`TG_PHONE_LOOKUPS_PER_DAY`, default 10, kept across restarts).
4. Groups: `get_participants`, `get_admins`, `get_member_admin_status`, `get_banned_users`, `get_recent_actions`.
5. Profile, stats, emoji, folders: `get_me`, `get_full_user`, `get_user_photos`, `get_user_status`, `get_bot_info`, `get_privacy_settings`, `get_channel_stats`, `get_message_stats`, `get_custom_emoji_packs`, `get_custom_emoji_pack`, `get_folder_limits`, `get_folder_snapshot`, `list_folders`, `get_folder`, `get_chatlist_invite`.
6. Media (read): `get_media_info`, `inspect_document`, `get_sticker_sets`, `get_gif_search`.
7. Local files (tier `write`: nothing changes on Telegram, but files are written to disk, only inside the export/download folder): `download_media`, `export_chat_history`, `export_unread_messages`. `download_media` works in two steps (size and estimated time first, then `confirm: true`), runs in the background with `tg_download_status` and `tg_cancel_download`, and refuses protected chats and files over `TG_DOWNLOAD_MAX_MB`. PDF text uses the pure-Go `ledongthuc/pdf` reader (pinned to a 2024 version, Go 1.24.0 kept).

### Phase 2: write tools (*draft*)
1. Messaging: `send_message`, `reply_to_message`, `send_scheduled_message`, `forward_message(s)`, `edit_message` (own), `pin_message`, `unpin_message`, `send_reaction`, `remove_reaction`, `create_poll`, `vote_poll`, `save_draft`, `clear_draft`, `send_typing`, `mark_as_read`, `mark_messages_read`, `set_default_send_as`, `send_contact`. Done: `send_message` already covered reply and schedule; `save_draft` is `tg_send`, `mark_as_read`/`mark_messages_read` are `tg_read` (with `max_id`). Everything other people see (forward, edit, pin, reactions, polls, votes, contact cards, typing) exists only with `TG_ALLOW_SEND=1` and shares the send policy; all but typing count toward the hourly limit. Edit refuses messages that are not yours (in Saved Messages everything is yours).
2. Media: `send_file`, `send_album`, `send_voice`, `send_sticker`, `send_gif`, `upload_file`, `edit_message_media`. Files only from an allowed local folder. Done: `upload_file` maps to `tg_send_file`. Added `tg_list_upload_files` so the assistant can see what is in the folder. Files come only from `TG_UPLOAD_DIR` (symlinks resolved, size cap `TG_UPLOAD_MAX_MB`), are uploaded only after the send checks pass, and count toward the send limit; the same file contents may go to at most 2 chats per hour.
3. Chats & topics: `mute_chat`, `unmute_chat`, `archive_chat`, `unarchive_chat`, `subscribe_public_channel`, `mark_topic_as_read`, `create_forum_topic`, `edit_forum_topic`, `enable_forum_topics`. Done: mute, archive and topic read only change this account's view and are always available. Joining takes only public usernames (no invite links) and is capped at 5 per hour. Creating, editing and toggling topics is visible to the group, so it needs `TG_ALLOW_SEND=1` and counts toward the send limit. Telegram requires closing a topic in its own request, so a rename plus close is sent as two.
4. Folders & contacts: `create_folder`, `update_folder`, `add_chat_to_folder`, `remove_chat_from_folder`, `reorder_folders`, `add_contact`, `set_contact_alias`, `delete_contact_alias`, `list_contact_aliases`. Done: `add_chat_to_folder`/`remove_chat_from_folder` map to `tg_folder_add`/`tg_folder_remove`. New folders take the lowest free id (Telegram accepts 2 to 255). `add_contact` by phone uses contacts.importContacts and counts toward the phone lookup cap. Aliases live in the `contact_aliases` table of the session database, point to `usr[id:hash]` so they survive username changes, and are accepted by the resolver everywhere (`@name` always means a username). Deleting folders and contacts is phase 3.

### Phase 3: destructive tools (*draft*, hidden by default, `confirm: true`)
1. Messages: `delete_message`, `delete_messages_bulk`, `delete_chat_history`, `delete_scheduled_message`, `unpin_all_messages`. Done: `delete_message` and `delete_messages_bulk` are one tool, `tg_delete_messages`, which deletes only ids it found in that chat and only your own messages unless `include_others`. `unpin_all_messages` looks for pinned messages first: Telegram answers it with FLOOD_WAIT when nothing is pinned.
2. Groups & admin: `create_group`, `create_channel`, `invite_to_group`, `leave_chat`, `upgrade_group_to_supergroup`, `edit_chat_title`, `edit_chat_photo`, `edit_chat_about`, `delete_chat_photo`, `promote_admin`, `demote_admin`, `edit_admin_rights`, `ban_user`, `unban_user`, `remove_user`, `set_default_chat_permissions`, `toggle_slow_mode`, `get_invite_link`, `export_chat_invite`, `import_chat_invite`, `join_chat_by_link`, `delete_forum_topic`. (`get_invite_link` and `export_chat_invite` create a new invite link on every call, so they are not reads.) Split into 3.2a (create, leave, upgrade, edit title/about/photo, delete topic: done), 3.2b (members and admins: done) and 3.2c (invite links: done; `get_invite_link` and `import_chat_invite` map to `tg_export_chat_invite` and `tg_join_chat_by_link`, and a read-only `tg_check_chat_invite` previews links). Member and admin tools were tested live only on group settings; adding, promoting and banning people need a second account and are covered by unit tests. Telegram sometimes answers create with RPC_CALL_FAIL (500) and creates the chat anyway, so the error says to check before retrying. `create_group` makes a supergroup unless `basic_group`; Telegram rate-limits creating several chats in a row.
3. Contacts: `delete_contact`, `block_user`, `unblock_user`, `import_contacts`. Done: `import_contacts` sends up to 10 numbers in one request and takes that many phone lookups from the daily cap at once (the 30-second gap applies once per request). Deleting and importing were not run live, so the real address book stayed untouched; block/unblock was checked live on a bot.
4. Profile & privacy: `update_profile`, `set_profile_photo`, `delete_profile_photo`, `set_privacy_settings`, `set_bot_commands`. Done. bots.setBotCommands works only for a bot login, so `tg_set_bot_commands` calls the Bot API with the bot's token from `TG_BOT_TOKENS` and picks the token by the bot's username. Telegram replaces all rules of a privacy setting at once, so `tg_set_privacy_settings` reads the current rules and keeps the exceptions unless `replace_exceptions`. Fixed on the way: `tg_get_privacy_settings` showed "my contacts" settings as "nobody". Tested live with restore: bio set and cleared again, a test photo set and deleted (the previous photo is current again), last_seen re-saved unchanged with exceptions kept.
5. Folders: `delete_folder`. Done. Shared folders (chat lists) are refused: leaving one belongs in the app, which asks about its chats.
6. Bot buttons: `press_inline_button` (a button can confirm an order or a payment; `tg_list_inline_buttons` stays a read tool). Done. The button is named by its exact text (index only for duplicates), only callback buttons are pressed, links are returned unopened, and buttons needing the 2FA password are refused. A real press was not run live; the refusal paths were.

### Phase 4: events
`wait_for_events`, `get_messages_after`, `wait_for_new_message`, `wait_for_settled_message`, `enable_incoming_feed`, `disable_incoming_feed`, `incoming_feed_status`. Read tier, except the feed switches.
- 4.1 (done): the updates support listed in phase 0 had not been built; it came here. `TG_EVENTS=1` turns off `NoUpdates`, runs gotd's updates manager from the current state (in memory, nothing replayed) and keeps the connection open, reconnecting every 30 s if it drops. New messages go to an in-memory ring (`TG_EVENT_LOG_SIZE`, default 2000) without text; broadcast channels, unknown channels and blocked chats are skipped (fail closed). `tg_wait_for_events` follows chigwell's after_seq/boot/gap/reset contract; `tg_get_messages_after` pages upwards from after_id.
- 4.2 (done): pending bursts of incoming private messages from people (not bots, not own, not Saved Messages), `wait_for_new_message` (peek), `wait_for_settled_message` (take) and the incoming feed (JSON lines, file mode 0600, takes bursts first). Unlike chigwell, `TG_EVENT_FEED=1` starts the feed with the server instead of on the first message.

### Phase 5: extras (optional, later)
Voice transcription (`transcribe_voice`), photo/video previews (`list_photos`, `open_photo`, `get_photo_sheet`, `view_video`, `prepare_upload`, `preview_custom_emoji`), multi-account (`list_accounts`), HTTP transport and webhooks.
- Voice transcription (`transcribe_voice`, and the speech part of `view_video`): dropped on the owner's call.
- 5.2 (done): `list_photos`, `open_photo`, `get_photo_sheet`, `view_video`, `preview_custom_emoji`. Images are returned as MCP image content and never saved (no `save_path`; `tg_download_media` saves files). Posted photos and videos of chats that forbid saving are refused. `view_video` uses ffmpeg/ffprobe limited to local files (`-protocol_whitelist file`), one video at a time, evenly spaced frames with near-duplicates dropped (no scene detection), temporary files removed afterwards. The contact sheet uses `golang.org/x/image` v0.36.0, the newest version that keeps Go 1.24.0.
- Multi-account (done): several accounts in one SQLite session database, one `sessions` row per label and an `account` column in every other table. One server runs them all; tools get an `account` argument (reads default to `TG_ACCOUNT`, writes must name it), and settings can be set per account with a `_<LABEL>` suffix. Old databases are migrated to `default` after a backup copy.
- HTTP transport, webhooks and `prepare_upload`: not planned. The owner runs the server only locally over stdio, which no other program can reach. If that ever changes: listen on 127.0.0.1 by default, require an access token, check the Origin header (DNS rebinding), and expose it remotely only through HTTPS (tunnel or reverse proxy).
- `prepare_upload` exists only for a remote client: it hands out a signed URL so the client can PUT a file onto the server's disk before sending it. A local client passes file paths in the uploads folder instead, so it is not needed here.
- Beyond the original: per-topic allow entries (`chat#12` in `TG_ALLOWED_CHATS`) and MCP tool annotations from the tiers, added to tools/list by a transport wrapper because mcp-golang v0.8.0 has none and the official Go SDK needs Go 1.25 from v1.4.1.

## Findings from the per-tool spec

The spec of all 157 tools (parameters, Telegram calls, results, edge cases) was extracted from the Python source into [chigwell-tools-spec.md](chigwell-tools-spec.md) and is the reference for every phase.

- **Classes differ on purpose.** chigwell marks 70 tools read, 12 write and 75 destructive; it flags almost every change as destructive, including `send_message`, `mark_as_read` and `mute_chat`. This plan uses three tiers so that reversible writes can be on by default and only the dangerous ones stay hidden.
- **Probable bugs in the original, fixed in the port instead of copied:** `create_poll` quiz mode sends no correct answer; `delete_chat_history` and `unpin_all_messages` make one call and can leave a large chat partly done; `clear_draft` ignores forum topics; `set_bot_commands` ignores `bot_username`; `create_group` always makes a basic group; `create_channel` returns the raw id instead of the `-100…` form; error formatting is broken in `resolve_username` and `export_unread_messages`.
- **No defined output in the original** for `get_privacy_settings`, `get_user_status`, `get_recent_actions`, `get_media_info` (raw object dumps): the port defines its own JSON.
- **Inconsistent result shapes** (`get_pinned_messages`, `get_message_reactions`, `get_drafts`): the port uses one message record and one result wrapper everywhere.
- **Libraries to replace in Go:** MP4/MOV metadata (width, height, duration, rotation) before sending video; PDF reading for `inspect_document`; image processing for previews (phase 5).

## Decisions

1. **Tool names:** keep the `tg_` prefix on every tool.
2. **Sandbox:** a private supergroup "MCP Sandbox Group" and a private channel "MCP Sandbox Channel" exist on the account. Live write and destructive tests run only there and in Saved Messages. Their references are in the local `.env` as `TG_SANDBOX_CHATS`, never in the repo.
3. **Second account:** the owner adds a second account of their own to the sandbox group, so ban/kick/promote/demote can be tested live after approval.
4. **`press_inline_button`:** destructive (hidden by default, needs `confirm: true`).

## Credits

Tool design and behaviour follow chigwell/telegram-mcp (Apache-2.0). The port is a reimplementation in Go; the README and a NOTICE file credit the original.
