# Telegram MCP server (chigwell/telegram-mcp) — tool porting spec for Go (gotd/td)

Source: Python FastMCP server, `telegram_mcp/tools/*.py` (157 `@mcp.tool` functions) on Telethon. This spec describes behaviour only; no code copied. Every tool also takes `account: Optional[str]=None` (multi-account selector, see 3.2); it is omitted from the param lists. Many tools also take an internal MCP `ctx` (Context) used only to ask the client for allowed file roots; it is omitted too.

## 1. Tool index (157 tools)

| # | module | name | class |
|---|---|---|---|
| 1 | accounts | list_accounts | read |
| 2 | chats | get_chats | read |
| 3 | chats | subscribe_public_channel | destructive |
| 4 | chats | list_topics | read |
| 5 | chats | mark_topic_as_read | destructive |
| 6 | chats | list_forum_topic_icons | read |
| 7 | chats | enable_forum_topics | destructive |
| 8 | chats | create_forum_topic | destructive |
| 9 | chats | edit_forum_topic | destructive |
| 10 | chats | delete_forum_topic | destructive |
| 11 | chats | list_chats | read |
| 12 | chats | get_chat | read |
| 13 | chats | search_public_chats | read |
| 14 | chats | resolve_username | read |
| 15 | chats | get_full_chat | read |
| 16 | chats | mute_chat | destructive |
| 17 | chats | unmute_chat | destructive |
| 18 | chats | archive_chat | destructive |
| 19 | chats | unarchive_chat | destructive |
| 20 | chats | get_common_chats | read |
| 21 | chats | get_message_read_by | read |
| 22 | chats | get_message_link | read |
| 23 | contacts | list_contacts | read |
| 24 | contacts | search_contacts | read |
| 25 | contacts | get_contact_ids | read |
| 26 | contacts | get_direct_chat_by_contact | read |
| 27 | contacts | get_contact_chats | read |
| 28 | contacts | get_last_interaction | read |
| 29 | contacts | resolve_phone | read |
| 30 | contacts | add_contact | destructive |
| 31 | contacts | delete_contact | destructive |
| 32 | contacts | block_user | destructive |
| 33 | contacts | unblock_user | destructive |
| 34 | contacts | import_contacts | destructive |
| 35 | contacts | export_contacts | read |
| 36 | contacts | get_blocked_users | read |
| 37 | contacts | send_contact | destructive |
| 38 | contacts | set_contact_alias | write |
| 39 | contacts | list_contact_aliases | read |
| 40 | contacts | delete_contact_alias | destructive |
| 41 | custom_emoji | get_custom_emoji_packs | read |
| 42 | custom_emoji | get_custom_emoji_pack | read |
| 43 | custom_emoji | preview_custom_emoji | read |
| 44 | events | wait_for_events | read |
| 45 | events | get_messages_after | read |
| 46 | events | wait_for_new_message | read |
| 47 | events | wait_for_settled_message | read |
| 48 | events | enable_incoming_feed | write |
| 49 | events | disable_incoming_feed | write |
| 50 | events | incoming_feed_status | read |
| 51 | folders | get_folder_limits | read |
| 52 | folders | get_folder_snapshot | read |
| 53 | folders | update_folder | destructive |
| 54 | folders | list_folders | read |
| 55 | folders | get_folder | read |
| 56 | folders | create_folder | destructive |
| 57 | folders | add_chat_to_folder | destructive |
| 58 | folders | remove_chat_from_folder | destructive |
| 59 | folders | delete_folder | destructive |
| 60 | folders | reorder_folders | destructive |
| 61 | folders | get_chatlist_invite | read |
| 62 | groups | create_group | destructive |
| 63 | groups | invite_to_group | destructive |
| 64 | groups | leave_chat | destructive |
| 65 | groups | get_participants | read |
| 66 | groups | create_channel | destructive |
| 67 | groups | upgrade_group_to_supergroup | destructive |
| 68 | groups | edit_chat_title | destructive |
| 69 | groups | edit_chat_photo | destructive |
| 70 | groups | edit_chat_about | destructive |
| 71 | groups | delete_chat_photo | destructive |
| 72 | groups | promote_admin | destructive |
| 73 | groups | demote_admin | destructive |
| 74 | groups | ban_user | destructive |
| 75 | groups | unban_user | destructive |
| 76 | groups | remove_user | destructive |
| 77 | groups | set_default_chat_permissions | destructive |
| 78 | groups | toggle_slow_mode | destructive |
| 79 | groups | edit_admin_rights | destructive |
| 80 | groups | get_admins | read |
| 81 | groups | get_member_admin_status | read |
| 82 | groups | get_banned_users | read |
| 83 | groups | get_invite_link | write |
| 84 | groups | join_chat_by_link | destructive |
| 85 | groups | export_chat_invite | write |
| 86 | groups | import_chat_invite | destructive |
| 87 | groups | get_recent_actions | read |
| 88 | media | send_file | destructive |
| 89 | media | send_album | destructive |
| 90 | media | edit_message_media | destructive |
| 91 | media | download_media | destructive |
| 92 | media | send_voice | destructive |
| 93 | media | upload_file | destructive |
| 94 | media | get_media_info | read |
| 95 | media | get_sticker_sets | read |
| 96 | media | send_sticker | destructive |
| 97 | media | get_gif_search | read |
| 98 | media | send_gif | destructive |
| 99 | media | list_photos | read |
| 100 | media | open_photo | read |
| 101 | media | get_photo_sheet | read |
| 102 | media | view_video | read |
| 103 | media | inspect_document | read |
| 104 | media | prepare_upload | write |
| 105 | messages | get_messages | read |
| 106 | messages | send_message | destructive |
| 107 | messages | send_scheduled_message | destructive |
| 108 | messages | get_scheduled_messages | read |
| 109 | messages | delete_scheduled_message | destructive |
| 110 | messages | list_inline_buttons | read |
| 111 | messages | press_inline_button | destructive |
| 112 | messages | list_messages | read |
| 113 | messages | transcribe_voice | read |
| 114 | messages | get_message_context | read |
| 115 | messages | get_send_as | read |
| 116 | messages | set_default_send_as | write |
| 117 | messages | forward_message | destructive |
| 118 | messages | forward_messages | destructive |
| 119 | messages | edit_message | destructive |
| 120 | messages | delete_message | destructive |
| 121 | messages | delete_chat_history | destructive |
| 122 | messages | delete_messages_bulk | destructive |
| 123 | messages | pin_message | destructive |
| 124 | messages | unpin_message | destructive |
| 125 | messages | unpin_all_messages | destructive |
| 126 | messages | send_typing | write |
| 127 | messages | mark_as_read | destructive |
| 128 | messages | mark_messages_read | destructive |
| 129 | messages | reply_to_message | destructive |
| 130 | messages | search_messages | read |
| 131 | messages | search_global | read |
| 132 | messages | get_history | read |
| 133 | messages | get_pinned_messages | read |
| 134 | messages | list_calls | read |
| 135 | messages | create_poll | destructive |
| 136 | messages | vote_poll | destructive |
| 137 | messages | send_reaction | write |
| 138 | messages | remove_reaction | destructive |
| 139 | messages | get_message_reactions | read |
| 140 | messages | save_draft | write |
| 141 | messages | get_drafts | read |
| 142 | messages | clear_draft | destructive |
| 143 | messages | export_unread_messages | write |
| 144 | messages | export_chat_history | write |
| 145 | profile | get_me | read |
| 146 | profile | update_profile | destructive |
| 147 | profile | set_profile_photo | destructive |
| 148 | profile | delete_profile_photo | destructive |
| 149 | profile | get_privacy_settings | read |
| 150 | profile | set_privacy_settings | destructive |
| 151 | profile | get_full_user | read |
| 152 | profile | get_bot_info | read |
| 153 | profile | set_bot_commands | destructive |
| 154 | profile | get_user_photos | read |
| 155 | profile | get_user_status | read |
| 156 | stats | get_channel_stats | read |
| 157 | stats | get_message_stats | read |

## 2. Totals

- read: 70
- write: 12
- destructive: 75
- total: 157

Per module: accounts 1, chats 21, contacts 18, custom_emoji 3, events 7, folders 11, groups 26, media 17, messages 40, profile 11, stats 2

Classification rule used: readOnlyHint=True -> read; else destructiveHint=True, or the name/behaviour deletes/bans/kicks/blocks/leaves/removes/revokes/clears/changes privacy or profile -> destructive; else write. Note the source marks most mutating tools destructiveHint=True (even mute_chat, send_message, mark_as_read), so 'destructive' is broad. Only 12 tools are plain write: set_contact_alias, enable_incoming_feed, disable_incoming_feed, get_invite_link, export_chat_invite, prepare_upload, set_default_send_as, send_typing, send_reaction, save_draft, export_unread_messages, export_chat_history. delete_contact_alias has no hints but is classed destructive by name.


## 3. Cross-cutting behaviour

Source helpers referenced below live in `telegram_mcp/runtime.py` unless noted. Port these once as middleware; tool blocks assume them.

### 3.1 Server and result envelope
- FastMCP server "telegram" (stdio or stateless streamable HTTP). Every TextContent/ImageContent block in a tool result is annotated `audience=["user"]`.
- Global per-call timeout `TELEGRAM_TOOL_TIMEOUT_SECONDS` (default 55 s; <=0 disables). On timeout: isError result "Telegram MCP tool timed out after Ns (code: GEN-TIMEOUT). Completion is unknown; a write may already have succeeded...".
- Most tools return a **string**. JSON-returning tools use `format_tool_result(records, metadata)` (sanitize.py) = `json.dumps({"results": records, **metadata}, ensure_ascii=False)`, datetimes ISO-8601. Some tools return plain text lines, Telethon reprs, or raw `json.dumps` (noted per tool). Image tools return MCP image content items (JPEG/PNG bytes) mixed with text.
- Untrusted text (names, titles, message text) passes through `sanitize_name` / `sanitize_user_content` (strip control chars / newlines in names, length caps; emoji kept where noted). Docstrings carry "untrusted user-generated content" warnings; keep them in tool descriptions.

### 3.2 Accounts (multi-account) [multi-account]
- Accounts are discovered from env: `TELEGRAM_SESSION_STRING_<LABEL>` / `TELEGRAM_SESSION_NAME_<LABEL>` (labels canonicalised: trim, lowercase, `-` -> `_`), plus unsuffixed `TELEGRAM_SESSION_STRING` / `TELEGRAM_SESSION_NAME` / pool `TELEGRAM_SESSION_STRINGS` -> label `default`. `TELEGRAM_API_ID`/`TELEGRAM_API_HASH` required. Optional `TELEGRAM_PROXY_*[_<LABEL>]`, `TELEGRAM_FLOOD_SLEEP_THRESHOLD` (default 60), device/app/lang overrides.
- Nearly every tool has `account: Optional[str]=None` (omitted from param lists below). Wrapper `@with_account(readonly, returns_chat_data)`:
  - single account: `account` optional, call once.
  - multi-account + explicit account: that client. Unknown label -> "Unknown account 'x'. Available accounts: a, b".
  - multi-account, no account, readonly=True: fan out concurrently to all accounts; string results joined as `[label]\n<result>` separated by blank lines; list results get a `[label]` text item before each account's content; if every account raised ToolError the combined text is raised.
  - multi-account, no account, write tool (or `returns_chat_data=True`, e.g. resolve_phone, mark_messages_read): returns "Error: 'account' is required. Available accounts: ...".
- Tools without `@with_account`: list_accounts (iterates all clients), prepare_upload (no account), events tools wait_for_events / wait_for_new_message / wait_for_settled_message (take `account` as a filter / resolver only), enable/disable_incoming_feed, incoming_feed_status.

### 3.3 Chat references (chat_id formats)
- Params named `chat_id, from_chat_id, to_chat_id, channel, contact_id, group_id` are **chat params** (`CHAT_PARAM_NAMES`); `user_id` and similar are member params (validated but not access-checked).
- Accepted forms: int or numeric string in **marked (Bot-API) form**: user `12345`, basic group `-4567`, channel/supergroup `-100<id>` (`get_marked_id`: channel -> -1000000000000-id, chat -> -id, user -> id). Also `@username` / `username`, `+phone`, `me`/`self`, and some tools accept `t.me/x` / `https://t.me/x` links (resolve_username, join/invite/addlist/addemoji link tools strip them themselves). Free text (e.g. a nickname) goes through alias resolution (3.6).
- `@validate_id(...)`: ints must fit int64 ("Invalid chat_id: X. ID is out of the valid integer range."); numeric strings become ints; non-int/str -> "Invalid <p>: X. Type must be an integer or a string."; validation errors return `VALIDATION-001`-coded text (or raise ToolError when `raise_errors=True`). Lists of IDs validated item-wise.
- `resolve_entity` / `resolve_input_entity` = Telethon get_entity / get_input_entity with: alias substitution, ensure-connected, on ValueError warm the cache with `get_dialogs()` and retry, then for a bare positive int try marked variants `-100<id>` and `-<id>` (not for alias-derived IDs). Go: gotd peer storage + `messages.getDialogs` warm-up + `contacts.resolveUsername` / `contacts.resolvePhone` equivalents.
- Entity type strings (`get_entity_type`): "User", "Group (Basic)", "Supergroup", "Channel", "Group"; list_chats filter type: user/group/channel.

### 3.4 Chat allowlist / blocklist / topic allowlist
- `TELEGRAM_ALLOWED_CHAT_IDS`: comma list of marked IDs and/or usernames (`@` optional, lowercased). Unset/blank = no allowlist. If set, **every** operation on a chat param must match by marked ID or username (entity resolved when the param is a string). Numbers are matched exactly as written; `-100123` never allows user `123`. Denial text: "Access to chat '<x>' is restricted by privacy policy (TELEGRAM_ALLOWED_CHAT_IDS)." (ErrorCategory PRIVACY).
- Topic entries `<chat>:<topicId>` (e.g. `-100123:5`, `@forum:1`; 1 = General) allow that chat **only within those forum topics**. Tools declared `topic_aware=True` filter/refuse per topic ("Forum topic N in chat 'x' is restricted ... only forum topic(s) 1, 5 are allowed."); every other tool touching such a chat is refused: "... only forum topic(s) ... are allowed, and <tool> cannot be limited to a topic." A chat also listed without a topic is allowed whole.
- `TELEGRAM_BLOCKED_CHAT_IDS`: same syntax (no topic entries). Semantics differ by tool kind: **read tools** (readonly wrapper) refuse blocked chats ("...(TELEGRAM_BLOCKED_CHAT_IDS).") and list/search tools drop blocked chats from results (get_contact_ids, search_contacts, search_global, get_drafts...). **Write tools** still perform the action on a blocked chat, but the reply is replaced by "Action response omitted because the chat is blocklisted." (so nothing about the chat leaks back). Blocked matching also applies to entities resolved inside the tool for the targeted chat.
- Listing tools apply `is_chat_allowed` per row and silently filter non-allowed chats (counts / pages may come out short; search_global notes "A page shortened by the chat allowlist is not the end of the results").

### 3.5 TELEGRAM_EXPOSED_TOOLS grammar (startup pruning)
- Value (case-insensitive): `<base>[+tool,tool][-tool,tool]`, base ∈ {`all` (default), `read-only`}.
  - `read-only` keeps only tools with readOnlyHint=True (the 70 'read' tools; note get_invite_link/export_chat_invite/export_* are NOT exposed in read-only although they are wrapped readonly).
  - `+list` (only valid with read-only, must be non-empty) adds named tools.
  - `-list` (non-empty) removes named tools from either base, e.g. `all-delete_chat_history`, `read-only+send_message-get_history`.
- Startup fails (SystemExit) on: unknown base; `+` with `all`; empty lists; names containing `+`/`-`; a tool in both lists; unknown tool names (hint: tool names use underscores); excluding a tool that the base already hides.
- Related: `TELEGRAM_FILE_EXTENSIONS=send_file:.pdf,.png;upload_file:.pdf` overrides per-tool extension allowlists (strict parse; tokens `.ext`).

### 3.6 Contact alias resolution [alias-store]
- Store: JSON file `TELEGRAM_ALIASES_FILE` or `$XDG_STATE_HOME|~/.local/state/telegram-mcp/aliases.json` (legacy `<repo>/aliases.json` read-only fallback). Shape `{alias_key: {"id": int, "name": str|null, "account": str|null}}` (legacy `{alias: id}` upgraded on read). Written atomically, 0600, under an flock on `<file>.lock`; unreadable file -> writes refused ("Saved contacts could not be read; no changes were written..."), corrupt file renamed `.corrupt-<ts>` on save.
- `alias_key`: NFC, trim, strip leading `@`, lowercase, `ё`->`е`, collapse whitespace.
- `is_handle_like` (never treated as alias): starts with `+`, digits (opt. `-`), `me`/`self`, or `^@?[A-Za-z0-9_]{5,}$`.
- Resolution order for a non-numeric string chat/user param: (1) exact saved alias -> its id (silent); (2) handle-like -> passed to Telegram as username/phone; (3) for chat params only: exactly one dialog whose title equals the text (case/whitespace-insensitive) -> that dialog; (4) else return the **ask-the-user JSON**: `{"error": "<unknown|confirm|ambiguous|stale>_contact", "reference", "nothing_sent": true, "candidates": [{alias,id,name}] (fuzzy matches, max 5), "known_aliases": first 20 keys, "instruction": "...call set_contact_alias(alias=..., chat_id=...) and retry once", "note"}`. Fuzzy matches (only when `TELEGRAM_CONTACT_FUZZY` true, default) are suggestions only, never auto-resolved: every query token must match a distinct alias token, tolerant of up to 3-char Russian inflection endings (shared stem >=4, SequenceMatcher ratio >=0.65). A saved alias whose id no longer resolves -> `stale_contact`.
- This JSON is returned verbatim as the tool result (not an error code).

### 3.7 Pagination conventions (vary per tool)
- `page` (1-indexed) + `page_size`: get_chats (20), get_messages (20), get_participants (200, max 1000; re-reads the prefix), search_global (20, 1..100, plus opaque `cursor`/`next_cursor` + `exhausted`; pass cursor with page=1).
- `limit` (+ sometimes `offset_*`/`max_id`): list_chats, list_messages, get_history (100), search_messages, list_topics (`offset_topic`), get_common_chats (`max_id` cursor, max 100), list_calls (1..500), get_messages_after (`after_id`, `has_more`), wait_for_events (`after_seq` + `boot`, `last_seq`, `reset`/`gap`).
- Exports walk history in pages of 100 and write to a file (`resume=True` skips chats already in the file).

### 3.8 Dates
- Day filters (list_messages, list_calls): `YYYY-MM-DD`, UTC; `to_date` inclusive to end of day. Error "Invalid from_date format. Use YYYY-MM-DD."
- Schedules (`schedule_date` in send_scheduled_message, send_file, send_album): ISO-8601 (`Z` ok) or Unix int; naive = UTC; must be in the future ("schedule_date must be in the future (got ..., now ...)" / "schedule_date could not be parsed...").
- create_poll `close_date`: ISO datetime (`Z` ok); export_chat_history `offset_date`: `YYYY-MM-DD` or ISO datetime.
- Output dates: ISO-8601 (UTC from Telegram) unless a text formatter prints them.

### 3.9 Errors
- Tools generally catch exceptions and **return** a string (not an MCP error) from `log_and_format_error(fn, err, prefix)`:
  - code = `<PREFIX>-ERR-<crc32(function_name) % 1000, 3 digits>`; PREFIX from ErrorCategory (CHAT, MSG, CONTACT, GROUP, MEDIA, PROFILE, AUTH, ADMIN, FOLDER, PRIVACY) chosen explicitly or by substring of the function name, else `GEN`; validation uses literal `VALIDATION-001`.
  - FloodWait: "Rate limit exceeded (FloodWait): Telegram requires waiting N seconds before repeating this operation. Do NOT retry immediately (code: ...)".
  - Telethon TypeNotFound (schema drift): "MTProto schema mismatch: ... (code: ...)".
  - RPCError: "An error occurred (code: X): Telegram returned <TG_ERROR_NAME> (<ClassName>)." Other: "An error occurred (code: X)." Exception text/IDs are never echoed or logged.
- Raised MCP errors (isError) only where noted: `raise_errors=True` validators (get_participants, mark_messages_read), forward_message(s) on blocked source, multi-account all-failed fan-out, timeout.
- Local floodgate (`TELEGRAM_FLOODGATE`, default on): sliding-window buckets per (account, category) from `@flood_category` — categories (calls/window) `send` 30/60 s, `history` 24/30 s, `admin_action` 10/60 s, `channel_lifecycle` 3/300 s, `resolve_guard` 20/60 s, `default` 1000/60 s — plus a circuit breaker per (tool, account) fed by real FloodWaits. A deferral returns (not raises) "Rate limit exceeded (FloodGate): local pacing requires waiting N seconds before repeating <tool>. Do NOT retry immediately (code: FLOODGATE-ERR-NNN)." Specs in vendored `telegram_mcp/floodgate/rate_limit_gate.py` (also has per-peer send specs not wired to tools).
- Rich-format sends without Premium: JSON `{"sent": false, "reason": "telegram_premium_required", "detail": ...}`.

### 3.10 Local files (file-path tools) [local-file]
- Paths must lie inside allowed roots: MCP client roots (`roots/list`, timeout `TELEGRAM_ROOTS_TIMEOUT_SECONDS`, default 10 s) or server roots from CLI args / `TELEGRAM_ALLOWED_ROOTS`; `TELEGRAM_SERVER_ROOTS_ONLY=1` skips roots/list; `TELEGRAM_ALLOW_SERVER_ROOTS_FALLBACK=1` uses server roots when the client returns none/fails. Empty client root list = deny-all ("<tool> is disabled because the client provided an empty MCP Roots list (deny-all).").
- Relative paths resolve against the first root; forbidden chars `* ? [ ] { } ~ NUL`; symlinks resolved then re-checked ("Path is outside allowed roots."). Default download location `<first_root>/<TELEGRAM_DOWNLOAD_SUBDIR|downloads>/`.
- Extension allowlists: send_voice .ogg/.opus; send_sticker .webp; set_profile_photo & edit_chat_photo .jpg/.jpeg/.png/.webp; preview_custom_emoji .webp/.png/.jpg/.jpeg/.tgs/.webm. Size caps: 200 MB (download_media, send_file, edit_message_media, upload_file), 100 MB send_voice, 10 MB send_sticker, 50 MB profile/chat photo, 20 MB preview_custom_emoji.

### 3.11 Audit log (TELEGRAM_AUDIT_LOG)
- Append-only JSONL, path `TELEGRAM_AUDIT_LOG` (resolved) or `<repo>/telegram_audit.log`; parent dirs created; failures swallowed; thread-locked.
- Record: `{"timestamp": ISO UTC, "account", "tool", "chat_id", "message_ids": [..]|null, "revoke": bool|null, "outcome": str, "extra"?: {...}}` — never message text.
- Written only by delete_message (`deleted`, `refused: foreign message ID`, `error: <Class>`), delete_messages_bulk (`deleted N of M messages`, `refused: foreign message IDs [..]`, `refused: MessageIdInvalidError`, `refused: ChatAdminRequiredError`, `error: <Class>`), delete_chat_history (`cleared <scope> (pts_count=N, offset=M)`, `refused: ChatAdminRequiredError`, `error: <Class>`).

### 3.12 Other env knobs referenced by tools
`TELEGRAM_LINK_DOMAIN` (default t.me, permalinks); `TELEGRAM_RESOLVE_PHONE_MAX_PER_DAY` / `_MIN_INTERVAL_SECONDS` / `_STATE_FILE` (resolve_phone quota); `TELEGRAM_TRANSCRIBE` (off|on-demand|auto), `TELEGRAM_TRANSCRIBE_ENGINE` (groq default | telegram | openai | whisper), `GROQ_API_KEY`, `TELEGRAM_TRANSCRIBE_OPENAI_URL/_API_KEY/_MODEL/_MAX_MB`, `TELEGRAM_TRANSCRIBE_GROQ_MAX_MB`, `TELEGRAM_TRANSCRIBE_LANGUAGE`, `TELEGRAM_TRANSCRIBE_TIMEOUT`, `TELEGRAM_TRANSCRIBE_MAX_VOICES/_MAX_SECONDS` (auto-prefetch budget), `TELEGRAM_TRANSCRIPT_CACHE_DIR` (sqlite cache), `TELEGRAM_TRANSCRIBE_WHISPER_*`; `TELEGRAM_VIDEO_MAX_MB` (view_video); `TELEGRAM_MEDIA_BASE_URL` (HTTP media links); `TELEGRAM_EVENT_LOG_SIZE`, `TELEGRAM_EVENT_FEED`, `TELEGRAM_EVENT_FEED_FILE` (events).

## 4. Dependencies outside plain MTProto

| dependency | tools |
|---|---|
| ffmpeg + ffprobe binaries (subprocess) | view_video |
| PIL / image processing | get_photo_sheet (collage via contact_sheet.py), view_video (near-duplicate frame fingerprint). open_photo, preview_custom_emoji, inspect_document return MCP Image content (bytes as-is, no PIL) |
| pypdf (PDF text extraction) | inspect_document |
| Speech-to-text (Groq whisper-large-v3-turbo over HTTP, OpenAI-compatible `/audio/transcriptions`, local faster-whisper, or Telegram Premium `messages.transcribeAudio`) + sqlite transcript cache | transcribe_voice, view_video (transcript track); get_messages, list_messages, search_messages, get_history (fill cached transcripts; prefetch new ones when TELEGRAM_TRANSCRIBE=auto) |
| HTTP media links (server-side `PUT /upload/...` and `GET /media/...` routes, `TELEGRAM_MEDIA_BASE_URL`, HTTP transport) | prepare_upload, download_media (returns a link when the client is remote); send_file/send_album/send_voice/send_sticker consume prepared uploads |
| Multi-account (fan-out / required account) | every `@with_account` tool; list_accounts iterates all; resolve_phone and mark_messages_read require `account` in multi mode |
| Update/event streams (Telethon `events.NewMessage` handlers, in-memory sequenced event log, settle/debounce, feed file) | wait_for_events, wait_for_new_message, wait_for_settled_message, enable_incoming_feed, disable_incoming_feed, incoming_feed_status (get_messages_after is plain history, used alongside) |
| Local alias store file | set_contact_alias, list_contact_aliases, delete_contact_alias, search_contacts; implicitly every tool taking a chat/user reference |
| Local filesystem (allowed roots) | send_file, send_album, edit_message_media, download_media, send_voice, upload_file, send_sticker, open_photo (save_path), preview_custom_emoji (save_path), edit_chat_photo, set_profile_photo, export_unread_messages, export_chat_history, enable_incoming_feed (feed file) |
| Audit log file | delete_message, delete_messages_bulk, delete_chat_history |
| Raw stats-DC connection (borrowed sender to `stats_dc`, STATS_MIGRATE handling) | get_channel_stats, get_message_stats |

## 5. Per-tool specs

Block format: class / params (`name:type=default`, `account` omitted) / telegram API / returns / notes. Tags in notes: [ffmpeg] [PIL] [transcription] [http-media-links] [events-stream] [multi-account] [local-file] [alias-store] [audit-log].

## accounts

### list_accounts
- class: read
- params: none (no `account` param; NOT wrapped in @with_account)
- telegram API: `client.get_me` (users.getFullUser / users.getUsers(inputUserSelf)) for every configured client
- returns: plain text, one line per configured account: `<label>: <name> (+<phone>) — <status>`; on per-account failure `<label>: (unable to fetch profile)`
- notes: iterates all clients (dict label -> client), so it covers every account. name = "first last" stripped, "Unknown" if empty, sanitized; phone "N/A" if missing (still prefixed "+"). status = UserStatus class name with "UserStatus" stripped, lowercased (online/offline/recently/lastweek/lastmonth/empty), "unknown" if none. No try/except around the whole tool; per-account errors swallowed. [multi-account]

## chats

Module-level helpers worth porting: `format_tool_result(records, metadata)` returns the JSON string `{"results": records, ...metadata}` (keys of metadata merged at top level). `get_entity_type` returns "User" | "Group (Basic)" | "Supergroup" | "Channel" | "Group"; `get_entity_filter_type` maps to user/group/channel. Two raw TL requests are hand-built because Telethon lacks them: `GetForumTopicsRequest` (channels.getForumTopics, ctor 0x0DE560D1; flags bit0 = q) and `CreateForumTopicRequest` (messages.createForumTopic, ctor 0x2F98C3D5; flags bit0 icon_color, bit2 send_as, bit3 icon_emoji_id). gotd has both natively (`ChannelsGetForumTopics` / `MessagesGetForumTopics`, `ChannelsCreateForumTopic` / `MessagesCreateForumTopic` depending on layer). `LAST_MESSAGE_TOPIC_WINDOW = 20`.

### get_chats
- class: read
- params: `page:int=1` — 1-indexed page; `page_size:int=20` — chats per page
- telegram API: `client.get_dialogs()` (all dialogs; messages.getDialogs paged)
- returns: JSON `{"results":[{"chat_id":<marked id>,"title":str}]}`; plain text "Page out of range." when start >= count
- notes: fetches ALL dialogs then slices in memory; allowlist/blocklist filter applied before paging. Users titled by person_name (first + last) or "Unknown"; sanitized. Bots: returns "Listing chats/dialogs is not supported for bot accounts (Telegram API restriction: bots cannot fetch dialog lists)." (BotMethodInvalidError). Errors via log_and_format_error.

### subscribe_public_channel
- class: destructive
- params: `channel:int|str` — channel/supergroup username or ID
- telegram API: `channels.JoinChannelRequest` (channels.joinChannel)
- returns: plain text "Subscribed to {title}." / "Already subscribed to {title}." (UserAlreadyParticipantError) / "Cannot subscribe: this channel is private or requires an invite link." (ChannelPrivateError)
- notes: @validate_id("channel"); title = entity.title or username, sanitized. flood: channel_lifecycle.

### list_topics
- class: read
- params: `chat_id:int|str` — forum supergroup; `limit:int=200` — max topics; `offset_topic:int=0` — pagination topic-id offset; `search_query:str|None=None` — title filter
- telegram API: raw channels.getForumTopics (offset_date=0, offset_id=0, q=search_query) when no topic allowlist; otherwise `messages.GetForumTopicsByIDRequest(peer, topics=sorted(allowed))` (messages.getForumTopicsByID)
- returns: JSON `{"results":[{id, title, total_messages?, unread? (only if >0), closed:bool, hidden:bool, last_activity? (ISO date of the topic's top_message from result.messages)}]}`
- notes: topic-aware. Guards: "The specified chat is not a supergroup." (not Channel+megagroup); "The specified supergroup does not have forum topics enabled."; "No topics found for this chat." With allowlist the by-ID result is filtered to allowed ids and casefold substring of search_query in title (offset/limit ignored). Title sanitized, max_length 256, "(no title)" fallback.

### mark_topic_as_read
- class: destructive
- params: `chat_id:int|str` — forum supergroup; `topic_id:int` — topic ID
- telegram API: raw channels.getForumTopics (limit 200, offsets 0) to find the topic; `messages.ReadDiscussionRequest(peer, msg_id=topic_id, read_max_id=topic.top_message)` (messages.readDiscussion)
- returns: plain text "Marked all messages as read in topic {topic_id} of chat {chat_id}."
- notes: NOT topic-aware in validate_id. Errors: "The specified chat is not a supergroup."; "Topic {topic_id} not found in chat {chat_id}." (only searches first 200 topics); "Topic {topic_id} has no top message." Does not check forum flag.

### list_forum_topic_icons
- class: read
- params: (none)
- telegram API: `messages.GetStickerSetRequest(stickerset=InputStickerSetEmojiDefaultTopicIcons, hash=0)` (messages.getStickerSet)
- returns: JSON `{"results":[{"icon_emoji_id":"<doc id as string>","emoji":str}]}`
- notes: emoji = DocumentAttributeCustomEmoji.alt, falling back to the pack emoticon mapping (packs[].documents -> emoticon). Docs without id skipped. Sanitized. Other custom emoji need Premium.

### enable_forum_topics
- class: destructive
- params: `chat_id:int|str` — supergroup; `tabs:bool=True` — show topics as tabs
- telegram API: `channels.ToggleForumRequest(channel, enabled=True, tabs=tabs)` (channels.toggleForum)
- returns: plain text "Forum topics enabled for {title}." / "Forum topics already enabled for {title}." / "The specified chat is not a supergroup."
- notes: requires admin with change-info right. Sets entity.forum=True locally after success. Title sanitized (fallback str(chat_id)).

### create_forum_topic
- class: destructive
- params: `chat_id:int|str` — forum supergroup; `title:str` — topic title; `icon_color:int|None=None` — icon color int; `icon_emoji_id:int|None=None` — custom emoji doc id
- telegram API: raw messages.createForumTopic (peer, title, random_id=secrets.randbits(63), icon_color, icon_emoji_id; send_as unused)
- returns: JSON `{"results":[{"chat_id":<marked>,"title":<clean title>,"topic_id"?:int}]}`
- notes: title sanitized max_length 128. topic_id best-effort from Updates: first update.message.id, else update.id (e.g. UpdateMessageID), else result.message.id; omitted if none. Errors: not a supergroup / "The specified supergroup does not have forum topics enabled. Use enable_forum_topics first." flood: admin_action.

### edit_forum_topic
- class: destructive
- params: `chat_id:int|str` — forum supergroup; `topic_id:int` — topic; `title:str|None=None`; `icon_emoji_id:int|None=None` — 0 removes icon; `closed:bool|None=None` — close/reopen; `hidden:bool|None=None` — hide/show General (id 1) only
- telegram API: `messages.EditForumTopicRequest(peer, topic_id, **changes)` (messages.editForumTopic)
- returns: JSON `{"results":[{"chat_id","topic_id", ...only the changed fields}]}`
- notes: only non-None fields are sent; if none: "Nothing to change: pass title, icon_emoji_id, closed or hidden." (checked before any API call). Forum supergroup guard same as create. Title sanitized max 128. flood: admin_action.

### delete_forum_topic
- class: destructive
- params: `chat_id:int|str` — forum supergroup; `topic_id:int` — topic to delete
- telegram API: `messages.DeleteTopicHistoryRequest(peer, top_msg_id=topic_id)` (messages.deleteTopicHistory), repeated while AffectedHistory.offset != 0
- returns: JSON `{"results":[{"chat_id","topic_id","deleted":true,"batches":N}]}`
- notes: max 100 batches (_DELETE_TOPIC_MAX_BATCHES); if exceeded: "Topic {topic_id} is still being deleted after {batches} batches; call delete_forum_topic again to continue." General (id 1) cannot be deleted (Telegram error). Irreversible. Forum guard as create. flood: admin_action.

### list_chats
- class: read
- params: `chat_type:str|None=None` — 'user'|'group'|'channel' (case-insensitive); `limit:int=20` — dialogs fetched before other filters; `unread_only:bool=False`; `unmuted_only:bool=False`; `archived:bool|None=None` — True archived only, False non-archived, None all; `with_about:bool=False` — fetch description per chat
- telegram API: `client.get_dialogs(limit, archived)` or, with blocklist, `client.iter_dialogs(archived)` collecting allowed until limit; with_about: `channels.GetFullChannelRequest` / `messages.GetFullChatRequest` / `users.GetFullUserRequest` per chat
- returns: JSON `{"results":[{chat_id, title (chats) | name (users), type (get_entity_type), username?, unread:int, unread_mark?:true, muted:bool, archived:bool, unread_mentions? (>0), about? (sanitized, max 200)}]}`; "No chats found matching the criteria." if empty or limit<=0
- notes: limit applied BEFORE type/unread/mute filters so fewer may return. muted = notify_settings.mute_until > now. unread_only keeps chats with unread_count>0 OR unread_mark. Post-filters archived by dialog.archived (pinned from other folders). about fetch failures -> "<error fetching description>". Bot accounts: "Listing chats is not supported for bot accounts (...)".

### get_chat
- class: read
- params: `chat_id:int|str` — ID or username
- telegram API: resolve_entity; `client.get_participants(entity, limit=0).total` (channels.getParticipants / messages.getFullChat); `messages.GetPeerDialogsRequest([InputDialogPeer])` (messages.getPeerDialogs); `client.get_messages(entity, limit=window, reply_to=topic?)` (messages.getHistory / getReplies)
- returns: JSON `{"results":[], id, title|name, type, username?, participants? (chats; null on error), phone?/bot/verified (users), has_photo:bool, current_avatar_id? (photo.photo_id), unread?, archived? (folder_id==1), last_message?:{sender,date,text,...link metadata}}`
- notes: topic-aware: with topic allowlist, last message read from the single allowed thread, or from the latest 20 messages filtered to allowed topics (General/several topics). Explicit access check returns PRIVACY-category error via log_and_format_error. Dialog/last-message failures are swallowed (logged). Uses getPeerDialogs, NOT get_dialogs(offset_peer) (deliberate bug fix). Text/names sanitized.

### search_public_chats
- class: read
- params: `query:str` — search text; `limit:int=20` — max results
- telegram API: `contacts.SearchRequest(q, limit)` (contacts.search)
- returns: JSON array (indent 2, not wrapped in results) of format_entity: {id (marked), name, type: "group"|"channel"|"user", username?, phone?}
- notes: chats + users concatenated; allowlist/blocklist filtered. flood: resolve_guard.

### resolve_username
- class: read
- params: `username:str` — bare, @handle, or t.me link
- telegram API: `contacts.ResolveUsernameRequest(username)` (contacts.resolveUsername)
- returns: JSON object `{query, username (normalized), peer_id (marked: user id / -100… / -chat), peer_type: user|channel|chat|unknown, ...}` + for users `{id, first_name, last_name, phone, is_bot, verified}` or for chats `{id (marked), title, participants_count, broadcast, megagroup}`
- notes: normalize_username strips whitespace, https://t.me/ | http://t.me/ | t.me/ prefixes, leading @, trailing /, ?query. Empty -> "Invalid username: must be a non-empty alphanumeric username." Pre-checks blocklist by username (returns check_chat_access text), then by peer_id after resolve. flood: resolve_guard. Source bug: except path calls log_and_format_error("normalize_username", "resolve_username", e, ...) with wrong arg order.

### get_full_chat
- class: read
- params: `chat_id:int|str` — channel/group username or ID
- telegram API: basic group (Chat/InputPeerChat): `messages.GetFullChatRequest(chat_id)` (messages.getFullChat); else `channels.GetFullChannelRequest` (channels.getFullChannel)
- returns: JSON object (compact) `{id (marked), title, username, about (sanitized, max 1024), participants_count, linked_chat_id}`
- notes: participants_count falls back to len(full_chat.participants.participants) for basic groups. Explicit access check -> PRIVACY error. Users not supported (GetFullChannel on a user fails -> error).

### mute_chat
- class: destructive
- params: `chat_id:int|str`
- telegram API: `account.UpdateNotifySettingsRequest(peer, InputPeerNotifySettings(mute_until=2**31-1))` (account.updateNotifySettings)
- returns: plain text "Chat {chat_id} muted." (fallback path "... muted (using alternative method).")
- notes: on ImportError/AttributeError retries with resolve_input_entity and dict settings (mute_until max, show_previews False, silent True) — Go port needs only the primary path.

### unmute_chat
- class: destructive
- params: `chat_id:int|str`
- telegram API: `account.UpdateNotifySettingsRequest(peer, InputPeerNotifySettings(mute_until=0))`
- returns: plain text "Chat {chat_id} unmuted." (fallback "... unmuted (using alternative method).")
- notes: mirror of mute_chat (fallback dict: mute_until 0, show_previews True, silent False).

### archive_chat
- class: destructive
- params: `chat_id:int|str`
- telegram API: `folders.EditPeerFoldersRequest([InputFolderPeer(peer, folder_id=1)])` (folders.editPeerFolders)
- returns: plain text "Chat {chat_id} archived."
- notes: folder_id 1 = Archive.

### unarchive_chat
- class: destructive
- params: `chat_id:int|str`
- telegram API: `folders.EditPeerFoldersRequest([InputFolderPeer(peer, folder_id=0)])`
- returns: plain text "Chat {chat_id} unarchived."
- notes: folder_id 0 = main list.

### get_common_chats
- class: read
- params: `user_id:int|str` — user ID or username; `limit:int=100` — clamped to 1..100; `max_id:int=0` — pagination cursor (last chat id of previous page)
- telegram API: `messages.GetCommonChatsRequest(user_id, max_id, limit)` (messages.getCommonChats)
- returns: plain text lines "Chat ID: {marked}, Title: {title}, Type: {type}, Username: @{u}" (title/username optional); "No common chats found with user {user_id}."
- notes: allowlist/blocklist filtered. Titles sanitized.

### get_message_read_by
- class: read
- params: `chat_id:int|str`; `message_id:int`
- telegram API: `messages.GetMessageReadParticipantsRequest(peer, msg_id)` (messages.getMessageReadParticipants)
- returns: JSON (indent 2) `{"chat_id": str(chat_id), "message_id", "read_by":[{"user_id","read_at": ISO|null}], "count"}`
- notes: handles ReadParticipantDate objects or plain int ids (older layers). Friendly texts: MsgTooOld -> "Read receipts unavailable ... message is too old or read receipts are disabled."; ChatAdminRequired -> "... admin rights are required."; UserNotParticipant -> "... you are not a participant of this chat."; PeerIdInvalid -> "Invalid chat: {chat_id}."; empty -> "No read receipts available for message ...". Small groups only, ~7 days. flood: history.

### get_message_link
- class: read
- params: `chat_id:int|str` — channel/supergroup; `message_id:int`; `thread:bool=False` — link opening the message in its discussion thread
- telegram API: `channels.ExportMessageLinkRequest(channel, id, grouped=False, thread)` (channels.exportMessageLink)
- returns: plain text "Link: {link}" plus "\nHTML: {html}" if present
- notes: non-Channel entity -> "Cannot export message link for this entity type ({TypeName}). Message links are only available for channels and supergroups."; empty link -> "Could not export link for message {id} in chat {chat_id}."

## contacts

Alias store (runtime.py, used by search_contacts and the three alias tools; also by resolve_entity/@validate_id everywhere) [alias-store]:
- File: `TELEGRAM_ALIASES_FILE` env, else `$XDG_STATE_HOME` (or `~/.local/state`) `/telegram-mcp/aliases.json`. Legacy fallback for reading only: `<package parent>/aliases.json` (used when default path missing and env unset; never written).
- Format: JSON object `{alias_key: {"id": int (marked id), "name": str|null, "account": str|null}}`; legacy `{alias: id}` rows upgrade on read; rows with bad id are skipped; name sanitized on load. Global across accounts (account field is informational only).
- `alias_key(text)`: Unicode NFC -> strip -> lstrip "@" -> lower -> "ё"->"е" -> collapse whitespace runs to single spaces.
- `is_handle_like(v)`: true if starts with "+", or (minus @ and leading -) all digits, or "me"/"self", or matches `^@?[a-zA-Z0-9_]{5,}$`. Handle-like strings are never alias keys and never alias-resolved.
- `load_aliases(strict=False)`: never raises normally (unreadable -> {} + warning); `strict=True` raises `AliasStoreUnreadable` on OSError/ValueError/TypeError or non-object JSON.
- `save_aliases`: mkdir parents; if the existing file is unparseable it is renamed to `<name>.corrupt-<unix ts>` first; writes via mkstemp (0600) in same dir + os.replace (atomic); keys re-normalized.
- `update_aliases(mutate)`: mkdir parents; exclusive `fcntl.flock` on `<path>.lock` (0600; no-op on Windows); `load_aliases(strict=True)` -> `mutate(aliases)` (mutates dict in place, returns tool result) -> `save_aliases` (always saved, even when mutate refused) -> returns mutate's result.
- `match_aliases(query)`: exact alias_key hit returns only that; else (unless empty, handle-like, or `TELEGRAM_CONTACT_FUZZY` false; default true) fuzzy: every query token must claim a distinct alias token (bipartite matching) via `_same_word` (shared prefix >=4, or equal length differing only in last char; each ending <=3 chars; difflib ratio >=0.65). `apply_alias` = exact keys only.

### list_contacts
- class: read
- params: (none)
- telegram API: `contacts.GetContactsRequest(hash=0)` (contacts.getContacts)
- returns: JSON `{"results":[{"id": user id (raw), "name", "username"?, "phone"?}]}`; "No contacts found." if no users
- notes: each user filtered through is_chat_allowed; name = person_name, sanitized.

### search_contacts
- class: read
- params: `query:str` — name/username/phone search term
- telegram API: `contacts.SearchRequest(q=query, limit=50)` (contacts.search); resolve_entity for alias ids only when the blocklist holds usernames
- returns: JSON `{"results":[alias records first: {"alias","id" (marked),"name","favorite":true,"match":"exact"|"similar"}, then users: {"id","name","username"?,"phone"?}]}`; "No contacts found matching '{query}'." if both empty
- notes: alias records from match_aliases(query) [alias-store]; "exact" when alias == alias_key(query). Both alias rows and users filtered by is_chat_allowed. Only users from result (not chats) are listed.

### get_contact_ids
- class: read
- params: (none)
- telegram API: `contacts.GetContactIDsRequest(hash=0)` (contacts.getContactIDs)
- returns: plain text "Contact IDs: id1, id2, ..." or "No contact IDs found."
- notes: filtered by is_chat_allowed; resolves each id to an entity only when blocklist contains usernames (errors ignored).

### get_direct_chat_by_contact
- class: read
- params: `contact_query:str` — name/username/phone substring
- telegram API: `contacts.GetContactsRequest(hash=0)`; `client.get_dialogs()` (all dialogs)
- returns: JSON `{"results":[{"chat_id","contact" (name),"username"?,"unread"? (if >0)}]}`; "No contacts found matching '{q}'."; "Found contacts: {names}, but no direct chats were found with them."
- notes: local match: case-insensitive substring in person_name or username; phone is case-sensitive substring. Allowlist/blocklist filtered. Bot accounts: dialogs treated as empty.

### get_contact_chats
- class: read
- params: `contact_id:int|str` — user ID or username
- telegram API: `client.get_dialogs()`; `client.get_common_chats(contact)` (messages.getCommonChats)
- returns: JSON `{"results":[{"chat_id","type":"Private","unread"?}, {"chat_id","title","type"}...], "contact_name", "contact_id"}`
- notes: non-User -> "ID {contact_id} is not a user/contact."; empty -> "No chats found with {name} (ID: {contact_id})." Common-chats errors swallowed; common chats filtered by allowlist/blocklist.

### get_last_interaction
- class: read
- params: `contact_id:int|str` — user ID or username
- telegram API: `client.get_messages(contact, limit=5)` (messages.getHistory)
- returns: JSON `{"results":[{"date","from":"You"|name,"text",...link metadata ({text,url} / {text,user_id})}], "contact_name","contact_id"}`
- notes: last 5 messages, newest first. Non-User -> "ID {contact_id} is not a user/contact."; none -> "No messages found with {name} (ID: {contact_id})." Text sanitized.

### resolve_phone
- class: read
- params: `phone:str` — international E.164 number with + and country code; spaces, dashes, dots, parentheses ignored
- telegram API: `contacts.ResolvePhoneRequest(phone=<digits without +>)` (contacts.resolvePhone)
- returns: plain text str(result) — Telethon repr of contacts.ResolvedPeer (peer, chats, users); "No contact found." if any returned entity is not allowed by allowlist/blocklist
- notes: with_account(readonly=False, returns_chat_data=True): in multi-account mode `account` is REQUIRED (each lookup spends that account's quota) [multi-account]. Validation regex after stripping " -().": `\+([1-9][0-9]{6,14})` (7-15 digits, no leading 0) else "Error: phone must be an international number starting with + and the country code (not 0), 7 to 15 digits in total." PhoneNotOccupied -> "No Telegram user found for this number, or the owner's privacy settings hide it from phone lookups."; PhoneNumberInvalid -> "Error: Telegram rejected this phone number as invalid. Pass it in international format with the country code." Other errors: CONTACT category, phone logged as "...<last 2 digits>". During the call the client's flood_sleep_threshold is set to 0 under a per-client lock so a FloodWait is raised, not auto-retried (a retry would be an uncounted lookup).
- rate limiter (resolve_phone_limit.py, checked via `reserve()` after connect, before the request): env read on every call. `TELEGRAM_RESOLVE_PHONE_MAX_PER_DAY` int 0..10000 (0/unset = no cap); `TELEGRAM_RESOLVE_PHONE_MIN_INTERVAL_SECONDS` float 0..86400 (0/unset = no spacing); `TELEGRAM_RESOLVE_PHONE_STATE_FILE` optional path. Malformed -> "Error: resolve_phone is disabled until the configuration is fixed: <VAR> must be a whole number from 0 to 10000." / "... must be a number of seconds from 0 to 86400." Disabled if both 0. Rolling 24 h window of attempt timestamps (wall clock); every admitted attempt counts whatever Telegram answers. Future timestamps clamped to now. Refusal wait = max(last+interval-now, oldest-of-last-N + 24h - now); refusal text "Error: resolve_phone refused locally ({reason}); no request was sent to Telegram. Retry in {ceil(wait), min 1} seconds, not sooner." with reason "lookups are spaced {interval:g} s apart" or "the limit of {N} lookups per 24 h is used up". Refusals record nothing. Kept list trimmed to last max(N,1). Without state file: in-memory list per process (reserve is synchronous to be race-free). With state file: mkdir parents, flock `<file>.lock`, JSON `{"attempts":[unix floats]}` (invalid: not list, >10000 entries, non-finite/bool -> "Error: resolve_phone refused: the file in TELEGRAM_RESOLVE_PHONE_STATE_FILE is not valid lookup state, so the remaining budget is unknown. Fix or delete the file (deleting it resets the count)."), atomic mkstemp+replace write only when changed; OSError -> "Error: resolve_phone refused: the file in TELEGRAM_RESOLVE_PHONE_STATE_FILE cannot be read or written, so this lookup could not be counted." Limiter is global (not per account) [local-file].

### add_contact
- class: destructive
- params: `phone:str|None=None` — phone with country code (required if no username); `first_name:str=""`; `last_name:str=""`; `username:str|None=None` — username (leading @ stripped)
- telegram API: username path: `contacts.ResolveUsernameRequest` then `contacts.AddContactRequest(id=InputUser(user_id, access_hash), first_name, last_name, phone="")` (contacts.addContact); phone path: `contacts.ImportContactsRequest([InputPhoneContact(client_id=0, phone, first_name, last_name)])` (contacts.importContacts)
- returns: plain text "Contact {first} {last} (@{u}) added successfully." (+" (no updates returned)" variant) / "Contact {first} {last} added successfully." / "Contact not added. Response: {repr}"
- notes: username takes precedence over phone. Errors: "Error: Either phone or username must be provided."; "Error: Username cannot be empty."; "Error: User with username @{u} not found."; "Error: Resolved entity is not a user." No validate_id; no allowlist check. Python alt-method fallback (dict contacts) not needed in Go.

### delete_contact
- class: destructive
- params: `user_id:int|str` — user ID or username
- telegram API: `contacts.DeleteContactsRequest(id=[user])` (contacts.deleteContacts)
- returns: plain text "Contact with user ID {user_id} deleted."
- notes: errors via log_and_format_error.

### block_user
- class: destructive
- params: `user_id:int|str`
- telegram API: `contacts.BlockRequest(id=user)` (contacts.block)
- returns: plain text "User {user_id} blocked."
- notes: flood: admin_action.

### unblock_user
- class: destructive
- params: `user_id:int|str`
- telegram API: `contacts.UnblockRequest(id=user)` (contacts.unblock)
- returns: plain text "User {user_id} unblocked."
- notes: flood: admin_action.

### import_contacts
- class: destructive
- params: `contacts:list` — list of dicts {phone, first_name, last_name?}
- telegram API: `contacts.ImportContactsRequest([InputPhoneContact(client_id=i, phone, first_name, last_name or "")])`
- returns: plain text "Imported {len(result.imported)} contacts."
- notes: all-or-nothing validation before connecting: every item must be a dict with truthy phone and first_name, else "Error: every contact needs a 'phone' and a 'first_name'; nothing was imported." client_id = list index.

### export_contacts
- class: read
- params: (none)
- telegram API: `contacts.GetContactsRequest(hash=0)`
- returns: JSON array (indent 2) of format_entity: {id, name, type:"user", username?, phone?}
- notes: no allowlist filtering applied.

### get_blocked_users
- class: read
- params: (none)
- telegram API: `contacts.GetBlockedRequest(offset=0, limit=100)` (contacts.getBlocked)
- returns: JSON array (indent 2) of format_entity for result.users
- notes: only first 100; no pagination; no allowlist filtering.

### send_contact
- class: destructive
- params: `chat_id:int|str` — target chat; `phone_number:str`; `first_name:str`; `last_name:str=""`; `vcard:str=""`; `topic_id:int|None=None` — forum topic (1 = General); `silent:bool=False` — no notification sound
- telegram API: `messages.SendMediaRequest(peer, media=InputMediaContact(phone_number, first_name, last_name, vcard), message="", random_id=random 63-bit, reply_to=InputReplyToMessage(reply_to_msg_id=topic_id) if topic_id, silent)` (messages.sendMedia)
- returns: plain text "Contact sent to chat {chat_id}.\nMessageIDs: [id]" (id null when not found in Updates)
- notes: flood: send. Topic sent as reply_to_msg_id (not top_msg_id).

### set_contact_alias
- class: write
- params: `alias:str` — free-text nickname to remember; `chat_id:str` — exact target: @username, phone, numeric ID, or an already-saved alias; `replace:bool=False` — required to repoint an alias already mapped to another id
- telegram API: resolve_entity(target) only (contacts.resolveUsername / users.getUsers / contacts.resolvePhone etc. as resolve_entity does)
- returns: JSON via format_tool_result with a dict (so `{"results": {...}}`): success `{"saved":true,"alias":key,"resolved":format_entity}` (no "resolved" if the target is blocked); refusal `{"saved":false,"reason":..., "detail":...}` with reasons: `alias_shadows_real_identifier` (alias key is_handle_like), `ambiguous_target` (+ "candidates":[{alias,id,name}] up to 5 from match_aliases), `target_not_found` (AliasNeedsUser from resolve), `alias_already_used` (+ "current": existing record), `alias_store_unreadable`. Empty key -> plain "Alias must not be empty."
- notes: [alias-store]. Not decorated with validate_id. Flow: key=alias_key(alias); empty/handle-like checks; if chat_id is non-handle-like string, it must be an EXACT saved alias (apply_alias -> int) else ambiguous_target (fuzzy never used for targets); resolve; access check (returns check_chat_access text if not allowed); then update_aliases stores `{id: marked id, name: format_entity name, account: account or "default"}`. alias_already_used when existing id != new id and not replace (same id overwrites silently). AliasStoreUnreadable -> alias_store_unreadable (nothing written). Learning loop: agent saves user's wording after an ask-the-user payload, then retries once.

### list_contact_aliases
- class: read
- params: (none)
- telegram API: none (local file only)
- returns: JSON `{"results":[{"id": marked id, "name": str|null, "aliases":[keys...]}]}` grouped by id (first-seen name, keys sorted alphabetically); plain "No aliases saved." when empty
- notes: [alias-store]. load_aliases non-strict (unreadable file -> empty -> "No aliases saved."). Not filtered by account or allowlist. readOnly, no openWorldHint.

### delete_contact_alias
- class: destructive
- params: `alias:str` — exact alias wording to forget
- telegram API: none (local file only)
- returns: plain text "Alias '{alias}' deleted." / "Alias '{alias}' not found."
- notes: [alias-store]. Exact match on alias_key(alias) only, no fuzzy matching. Runs through update_aliases (locked, strict load); AliasStoreUnreadable not special-cased, so it surfaces via log_and_format_error. File is rewritten even when not found.

## custom_emoji

### get_custom_emoji_packs
- class: read
- params: `query:str=None` — search keyword; `featured:bool=False` — featured packs instead of installed; `limit:int=50` — max packs returned
- telegram API: query (non-blank, stripped) -> `messages.SearchEmojiStickerSetsRequest(q, hash=0)` (messages.searchEmojiStickerSets); elif featured -> `messages.GetFeaturedEmojiStickersRequest(hash=0)` (messages.getFeaturedEmojiStickers); else `messages.GetEmojiStickersRequest(hash=0)` (messages.getEmojiStickers, installed)
- returns: JSON array (indent 2) of {id (string), title (sanitized), short_name, count, archived, official, masks, emojis (default True), url "https://t.me/addemoji/<short_name>" or null, installed_date (ISO, only if set)}
- notes: precedence query > featured > installed. Each item may be a StickerSetCovered-like wrapper; the StickerSet is `item.set` (fallback item itself). Truncated client-side at `limit` (no server-side limit). Errors via log_and_format_error.

### get_custom_emoji_pack
- class: read
- params: `pack:str` — short name or link (t.me/addemoji/X, t.me/addstickers/X, tg://addemoji?set=X, plain name)
- telegram API: `messages.GetStickerSetRequest(stickerset=InputStickerSetShortName(short_name), hash=0)` (messages.getStickerSet)
- returns: JSON object (indent 2) {pack: {id (string), title (sanitized), short_name, count, is_emoji, archived, official, url "https://t.me/addemoji|addstickers/<short>" or null}, emojis: [{document_id (string), id (same string), alt, emoji (same as alt, sanitized), free, format "animated"|"video"|"static", mime_type}]}
- notes: short name extraction (extract_pack_short_name): regex `(?:addemoji|addstickers)/([A-Za-z0-9_]+)`, then `set=([A-Za-z0-9_]+)`, then whole string if `^[A-Za-z0-9_]+$`, else last path segment stripped of non [A-Za-z0-9_]. Empty -> "Invalid pack name or URL provided."; StickersetInvalid -> "Emoji pack '<name>' not found or is invalid."; no set -> "Emoji pack '<name>' has no set metadata.". alt: from result.packs (emoticon -> documents map, first wins), overridden by DocumentAttributeCustomEmoji.alt (+ free flag) or DocumentAttributeSticker.alt. format: animated if mime application/x-tgsticker or DocumentAttributeAnimated; video if mime video/webm or DocumentAttributeVideo; else static. Works for sticker packs too.

### preview_custom_emoji
- class: read
- params: `document_id:int|str` — custom emoji document id; `thumbnail:bool=True` — try the static thumbnail first; `save_path:str=None` — also save the bytes under allowed roots
- telegram API: `messages.GetCustomEmojiDocumentsRequest(document_id=[id])` (messages.getCustomEmojiDocuments); `client.download_media(doc, file=bytes, thumb=-1)` (largest thumb) then fallback full `download_media(doc)` (upload.getFile)
- returns: an Image (jpeg/png/webp) alone; or [text "Custom emoji <id> saved to <path>.", Image] when saved; or text "Custom emoji <id> downloaded and saved to <path>." for non-image formats when saved; else text explaining format '<tgs|webm|...>' (<mime>) cannot be rendered, suggest thumbnail=True or save_path
- notes: document_id must parse to positive int else "Invalid document_id: must be a positive integer."; empty docs -> "Custom emoji with document ID <id> not found."; no bytes -> "Failed to download media for custom emoji <id>.". Format sniffed from magic bytes: FFD8FF jpg, 89PNG png, RIFF..WEBP webp (renderable); 1F8B tgs; 1A45DFA3 webm; default ext .webp but not rendered. Thumbnail failure is swallowed and falls back to full download. Save uses _resolve_writable_file_path(default_filename "custom_emoji_<id><ext>", tool preview_custom_emoji: ext allowlist .webp/.png/.jpg/.jpeg/.tgs/.webm, 20 MB), mkdir parents. Uses MCP roots. [local-file]

## events

**Event subsystem.** Two independent in-memory mechanisms, both fed by Telethon handlers attached at module import (`register_incoming_handlers`, once per configured client): (1) `events.NewMessage(incoming=True)` -> `_on_new_incoming` feeds the debounce/pending-burst map; (2) `events.NewMessage()` (incoming AND outgoing sent from the owner's other devices; Telethon never dispatches messages this client sent itself) -> `_on_message_event(event, account_label)` feeds the event log. In gotd, both map to `UpdateNewMessage`/`UpdateNewChannelMessage`/`UpdateShortMessage`/`UpdateShortChatMessage` via the updates dispatcher (filter out own-session sends for the log, `out=false` for the burst map).
- **Event log (bridges).** Bounded ring `deque(maxlen=TELEGRAM_EVENT_LOG_SIZE)`, default 2000, read once at import; `0` disables recording entirely (invalid/negative -> warning + default). Global monotonically increasing `_event_seq` (starts 0, +1 per appended event, per process, shared by all accounts). `_event_boot` = random 16-hex token per process start. Only private chats (`User`), basic groups (`Chat`) and megagroups are recorded; broadcast channels are dropped (`is_group is None` -> fetch chat to decide). Allowlist/blocklist and forum-topic allowlist are applied at record time (fetching the chat entity only when needed). Record fields: account, chat_id (marked), chat_type private|group|supergroup, message_id, sender_id, sender_name (cached sender only, sanitized), sender_bot, out, addressed (never if out; always in private; in groups = Telegram `mentioned` flag), topic (forum topic id, 1=General; only if forum or topic-limited), reply_to (real reply, not topic root), service (has action), date (UTC ISO 'Z'), private `_chat` entity (stripped on output). No message text, nothing on disk. Each append wakes waiters via a one-shot asyncio.Event per "generation" (swap-then-set, so no lost wake-ups). Gap semantics: `gap = after_seq+1 < oldest_retained_seq && after_seq < head` (events dropped from ring; gap is global, not per chat). Reset: `boot` mismatch or `after_seq > head` -> `{reset:true,gap:true,last_seq:head,events:[]}`; consumer must resync from history via get_messages_after.
- **MCP Events protocol (event_source.py / event_protocol.py / event_webhooks.py).** Same ring is also exposed as MCP extension `io.modelcontextprotocol/events`, event name `telegram.message.created`, methods `events/list|poll|stream|subscribe|unsubscribe` (not tools). Args: `account` (required with multiple accounts), exactly one of `chat_id` or `all_chats:true`, `include_outgoing` (default false). Payload = {account, chat_id, message_id, timestamp}; eventId = "evt_"+sha256("account:chat_id:message_id"); cursor = "v1.<boot>.<seq>" (bad boot / out-of-window -> restart at oldest retained with truncated=true). poll: maxEvents <=100, maxAgeMs replay filter, nextPollMs=1000. stream: notifications/events/{active,event,heartbeat,terminated}, heartbeat 30 s. Webhooks: HTTPS-only public-IP callbacks (DNS pinned, non-global IPs refused), `whsec_` secrets (24-64 bytes) with Standard-Webhooks style HMAC-SHA256 `v1,<b64>` signature over "id.ts.body", verification challenge, ttlMs default 1 h max 24 h, max 100 subscriptions, persisted to a JSON file, secret rotation grace 300 s. Scope (account still configured, chat still allowed) rechecked on every read.
- **Pending-burst / settle (debounce).** `_pending_msgs: chat_id -> {first_ts,last_ts,count,first_id,last_id,name,username}` (monotonic clock). Only incoming private messages from non-bot, non-self senders that pass the allowlist. Each new message bumps last_ts/count and min/max ids (handlers may interleave) and sets a shared activity asyncio.Event. A chat is "settled" when `now - last_ts >= settle`. Consumers that pop a burst: wait_for_settled_message and the feed loop (first scanner wins; do not mix). wait_for_new_message only peeks.
- **Incoming feed file.** Optional background task (`_feed_loop`) that pops each settled burst and appends one JSON line `{chat_id,name,username,message_count,first_message_id,last_message_id,burst_seconds,ts}` to the feed file (pop only after a successful write; write error -> log, sleep 1 s, retry). Path: `TELEGRAM_EVENT_FEED_FILE` (must have existing parent dir) else `$XDG_STATE_HOME/telegram-mcp/incoming_feed.jsonl` (default `~/.local/state/...`, dir auto-created). Opened O_APPEND|O_CREAT with mode forced to 0600 via fchmod (skipped on Windows). `TELEGRAM_EVENT_FEED` truthy -> one-shot autostart on the first incoming message (default settle 6000 ms); any explicit start/disable consumes the autostart so it is never resurrected.

### wait_for_events
- class: read
- params: `chat_id:int|str|None=None` — only this chat (ID, username, alias); `after_seq:int=0` — last seq seen; -1 = start at head without replay; `boot:str|None=None` — boot from previous result; `timeout:float=50.0` — max wait seconds; `limit:int=100` — max events
- telegram API: none for the wait itself (reads in-memory log); `resolve_entity` (client.get_entity) only to resolve a non-int chat_id / for allowlist check
- returns: JSON string `{boot, gap:bool, last_seq, events:[...]}` (+`reset:true` on restart/after_seq>head); events = log records without null fields and private keys; `account` key only in multi-account mode
- notes: validate_id topic-aware; NOT wrapped by @with_account here: `account` filters events to that account label (events with account None also pass) and is required with several accounts when chat_id is a username/alias. limit clamped 1..500; timeout clamped 0..min(100, TELEGRAM_TOOL_TIMEOUT_SECONDS-5). Returns immediately when there are events or a gap; `last_seq` = seq of last returned event if the batch hit `limit`, else current head. Chat denied by allowlist -> privacy error via log_and_format_error. [events-stream] [multi-account] [alias-store]

### get_messages_after
- class: read
- params: `chat_id:int|str` — chat; `after_id:int|None=None` — exclusive lower message id (>=0); `limit:int=50` — max messages (clamped 1..100)
- telegram API: `client.get_messages(entity, limit, min_id=after_id, reverse=True, [reply_to=topic])` (messages.getHistory / messages.getReplies for a single allowed topic); without after_id `client.get_messages(entity, limit)` reversed; `topics_for_messages` (channels.getForumTopicsByID) for titles
- returns: JSON string `{chat_id (marked), chat_type private|group|supergroup|channel, has_more, messages:[list_messages record + date (UTC Z), out, mentioned, addressed], topics?:{id:title}, next_after_id?}`; oldest first
- notes: validate_id topic-aware; flood: history. after_id<0 -> VALIDATION-001 "after_id must not be negative.". has_more = fetched count >= limit (newer remain with after_id, older exist without). Messages of non-allowed forum topics dropped; `next_after_id` = max fetched id when a topic allowlist applies (so callers advance past dropped messages). addressed always false for broadcast channels. text/sender/topics sanitized/untrusted.

### wait_for_new_message
- class: read
- params: `timeout:float=50.0` — max seconds to block; `chat_id:int|str|None=None` — wait for this chat only
- telegram API: none (in-memory pending map); resolve_entity only for a non-int chat_id
- returns: JSON string `{"event":true,"pending_chats":[{chat_id,name,username,count,last_message_id}]}` or `{"event":false,"reason":"timeout","waiting_for":<target|null>}`
- notes: does NOT consume bursts (peek only); returns at once if anything is already pending for the target. Activity in other chats wakes the loop but it keeps waiting for the target. Pending chats filtered by allowlist. While the feed is enabled the feed task consumes bursts, so this may miss them. account only used to resolve chat_id. [events-stream] [alias-store]

### wait_for_settled_message
- class: read
- params: `settle_ms:int=6000` — quiet period after the last message; `max_wait_ms:int=50000` — total max block; `chat_id:int|str|None=None` — only this chat
- telegram API: none (in-memory); resolve_entity only for a non-int chat_id
- returns: JSON string burst summary `{"event":true,chat_id,name (sanitized),username,message_count,first_message_id,last_message_id,burst_seconds}` or `{"event":false,"reason":"timeout","waiting_for":...}`
- notes: consumes (pops) the settled chat's burst, so the next call returns the next chat. Sleeps until the soonest pending chat would settle (new messages reset its timer), else blocks on the activity event. With chat_id, other chats' bursts stay pending. Competes with the incoming feed (first scanner wins). [events-stream] [alias-store]

### enable_incoming_feed
- class: write
- params: `settle_ms:int=6000` — quiet period before a burst is written to the feed
- telegram API: none (starts local asyncio task)
- returns: JSON string feed state `{enabled, feed_file, settle_ms, watch_command:"tail -n 0 -F <path>", watch_command_for_one_chat:"tail ... | grep --line-buffered '\"chat_id\": <ID>'", autostart_pending}`
- notes: touches/creates the feed file first (0600) so a bad path fails with no orphan task. Idempotent: already enabled with same settle_ms -> returns state; different settle_ms -> cancel and restart. Marks env autostart as consumed. No account param. Intended for Claude Code Monitor-style watchers only. [events-stream] [local-file]

### disable_incoming_feed
- class: write
- params: none
- telegram API: none
- returns: plain text "Incoming feed disabled." or "Incoming feed is not enabled."
- notes: cancels the feed task; pending bursts then remain for wait_for_settled_message. Autostart will not re-enable it. [events-stream]

### incoming_feed_status
- class: read
- params: none
- telegram API: none
- returns: JSON string feed state (same shape as enable_incoming_feed)
- notes: `autostart_pending` true when TELEGRAM_EVENT_FEED is truthy, feed not running and autostart not yet consumed. [events-stream] [local-file]

## folders

**DialogFilter mapping.** Folders = `messages.getDialogFilters` (`messages.GetDialogFiltersRequest`; result has `.filters` and `tags_enabled`). Types: `DialogFilterDefault` (id 0, "All chats", system), `DialogFilter` (private, ids 2..), `DialogFilterChatlist` (shared folder; no rule flags, no exclude_peers, has `has_my_invites`). Tool field -> TL field: title (TextWithEntities.text) / title_entities (TextWithEntities.entities, TL MessageEntity* dicts with `_` class name) -> `title`; emoticon -> `emoticon`; color (-1..6) -> `color`; title_noanimate -> `title_noanimate`; rule flags contacts, non_contacts, groups, broadcasts, bots, exclude_muted, exclude_read, exclude_archived -> same-named flags; include_chat_ids -> `include_peers`, pinned_chat_ids -> `pinned_peers` (ordered), exclude_chat_ids -> `exclude_peers` (peer ids are Telethon marked ids via `utils.get_peer_id`; `InputPeerSelf` mapped to own user id via get_me). Write = `messages.updateDialogFilter(id, filter)` (`filter=None` deletes); order = `messages.updateDialogFiltersOrder`. Revision = sha256 of canonical JSON `{id, type, definition}` with include/exclude id lists sorted (pin and entity order significant), sort_keys, ensure_ascii.

### get_folder_limits
- class: read
- params: none
- telegram API: `client.get_me()` (users.getUsers self) for `premium`; `help.GetAppConfigRequest(hash=0)` (help.getAppConfig) -> JsonObject
- returns: JSON string (indented) `{premium:bool|null, config_available:bool, limits:{folders, chats_per_folder, pinned_per_folder}, config_keys:{...}, title_limit_utf16:12, unknown_limits:"Unknown limits defer to Telegram's server validation."}`
- notes: tier suffix `_premium` or `_default` by me.premium; keys `dialog_filters_limit_<tier>`, `dialog_filters_chats_limit_<tier>`, `dialogs_folder_pinned_limit_<tier>`. Only positive integral JsonNumber values accepted; anything missing/unusable (or premium unknown) -> null, never invented defaults. get_me/app-config failures swallowed (premium null / config_available false). Title limit 12 UTF-16 units is a hard-coded client limit.

### get_folder_snapshot
- class: read
- params: none
- telegram API: `messages.GetDialogFiltersRequest` (messages.getDialogFilters); `client.get_me()` only if any peer list contains InputPeerSelf
- returns: JSON string `{schema_version:1, folders:[state], folder_order:[ids in server order], tags_enabled, scope:"folder definitions only; shared invite state and chat state are not restorable"}`; state = default `{id:0,type:"system",editable:false}` or `{id, type:"private"|"shared", editable, definition:{title, title_entities, emoticon, color, title_noanimate, include_chat_ids, pinned_chat_ids, exclude_chat_ids?, + 8 rule flags (private only)}, has_my_invites? (shared), revision}`
- notes: refused with plain "Error: complete folder snapshots are unavailable with a chat allowlist." / "...with a chat blocklist." when either list is enabled. No chat resolution, no access hashes; title kept verbatim (NOT sanitized) for restoration. Private `definition` is a valid update_folder patch. Missing self identity -> error "Account identity is unavailable; snapshot would be incomplete."

### update_folder
- class: destructive
- params: `folder_id:int` — existing private folder id (2..2^31-1); `patch:Dict[str,Any]` — fields to change (title, title_entities, emoticon, color, title_noanimate, 8 rule flags, include_chat_ids, pinned_chat_ids, exclude_chat_ids); `expected_revision:str|None=None` — revision from get_folder_snapshot
- telegram API: `messages.GetDialogFiltersRequest` (twice: read + pre-write recheck), `resolve_input_entity` (contacts.resolveUsername/get_input_entity) for unknown peer ids, `client.get_me()`, `help.GetAppConfigRequest` (limits), `messages.UpdateDialogFilterRequest(id, filter)` (messages.updateDialogFilter)
- returns: JSON string `{success:true, folder_id, changed:bool, revision}` (changed=false and no write when the resulting revision equals the current one); errors as plain "Error: ..." strings
- notes: validation (all "Error: ..." via log_and_format_error user_message, FOLDER category): unknown keys; title nonempty <=12 UTF-16 units; flags bool|null; color int -1..6|null; emoticon str|null; peer lists unique nonzero int64 marked ids; title_entities offsets within UTF-16 text. Omitted fields preserved (deepcopy of current filter); peer lists REPLACE ([] clears); title change clears entities unless title_entities given; null clears flags/display fields. Peers already in the folder reused as-is, others resolved and must map back to the exact requested id ("resolved peer identity differs from requested ID."). Refuses: chat allowlist enabled; folder not found "Error: folder N not found."; shared "Error: shared folders cannot be edited by update_folder."; no include/pinned peer and no inclusion rule; include∩exclude overlap; explicit include(+pinned) or exclude count > chats_per_folder limit; pinned > pinned_per_folder (limits only enforced when known). expected_revision semantics: if given and != current revision -> "Error: folder changed since the snapshot; read a fresh snapshot first."; independently, a second getDialogFilters right before writing must still match the pre-edit revision else "Error: folder changed while preparing the update; read a fresh snapshot first." (optimistic check, no atomic CAS on Telegram's side).

### list_folders
- class: read
- params: none
- telegram API: `messages.GetDialogFiltersRequest`
- returns: JSON string `{folders:[...], count}`; private: `{id, title (sanitized), emoticon, contacts, non_contacts, groups, broadcasts, bots, exclude_muted, exclude_read, exclude_archived, included_peers_count, excluded_peers_count, pinned_peers_count}`; shared: `{id, title, emoticon, type:"shared", included_peers_count, pinned_peers_count}`; or plain "No folders found. Create one with create_folder tool."
- notes: skips DialogFilterDefault; calls ensure_connected. Counts are not allowlist-filtered.

### get_folder
- class: read
- params: `folder_id:int` — folder id from list_folders
- telegram API: `messages.GetDialogFiltersRequest`; `resolve_entity` (client.get_entity) per include/exclude/pinned peer
- returns: JSON string `{id, title, emoticon, included_chats:[{id (marked), name, type, username?}], excluded_chats:[{id,name,type}], pinned_chats:[...], filters:{8 rule flags}}` (private) or with `type:"shared"` instead of filters; or plain "Folder with ID N not found. Use list_folders to see available folders."
- notes: chats outside allowlist/blocklist silently omitted; unresolvable peers shown as `{id:str(peer), name:"Unknown", type:"Unknown"}` unless blocked or an allowlist is active. Names sanitized. ensure_connected.

### create_folder
- class: destructive
- params: `title:str` — folder name; `emoticon:str|None=None`; `chat_ids:List[int|str]|None=None` — chats to include; `contacts:bool=False`; `non_contacts:bool=False`; `groups:bool=False`; `broadcasts:bool=False`; `bots:bool=False`; `exclude_muted:bool=False`; `exclude_read:bool=False`; `exclude_archived:bool=True`
- telegram API: `messages.GetDialogFiltersRequest`; get_folder_limits path (`client.get_me`, `help.GetAppConfigRequest`); `resolve_input_entity` per chat; `messages.UpdateDialogFilterRequest(id=new_id, filter=DialogFilter(...))`
- returns: JSON string `{success:true, folder_id, title, emoticon, included_chats_count}`
- notes: new id = smallest free id >= 2 (0/1 reserved). Pre-checks folder count (DialogFilter+Chatlist) against app-config limit: "Cannot create folder: you've reached Telegram's folder limit of N for your Premium|regular account (K folders). Delete a folder first."; server `DIALOG_FILTERS_TOO_MUCH` -> similar message without numbers. Unresolvable chat -> "Failed to resolve a requested chat."; with allowlist, non-allowed chats (except self) -> check_chat_access message. Title not length-validated locally; title stored as TextWithEntities(title, []); pinned/exclude lists empty.

### add_chat_to_folder
- class: destructive
- params: `folder_id:int` — folder id; `chat_id:int|str` — chat to add; `pinned:bool=False` — also pin in this folder
- telegram API: `messages.GetDialogFiltersRequest`; `resolve_input_entity`; `messages.UpdateDialogFilterRequest` with rebuilt DialogFilter or DialogFilterChatlist (all original fields copied)
- returns: plain text "Chat X added to folder N[ (pinned)]." / "Chat X is already in folder N." / "Folder with ID N not found. Use list_folders..." / "Failed to resolve a requested chat."
- notes: validate_id on chat_id. Idempotent: compares by `utils.get_peer_id`; appends to include_peers if missing, to pinned_peers if pinned and missing. Also attempts shared (Chatlist) folders. Rebuild keeps title (with entities), emoticon, flags, exclude_peers, title_noanimate, color.

### remove_chat_from_folder
- class: destructive
- params: `folder_id:int` — folder id; `chat_id:int|str` — chat to remove
- telegram API: `messages.GetDialogFiltersRequest`; `resolve_input_entity`; `messages.UpdateDialogFilterRequest` with rebuilt filter
- returns: plain text "Chat X removed from folder N." / "Chat X was not in folder N." / not-found / "Failed to resolve a requested chat."
- notes: validate_id on chat_id. Removes peer from include_peers and pinned_peers (not exclude_peers). Server may reject a resulting empty folder (no local check). Same field-preserving rebuild as add_chat_to_folder.

### delete_folder
- class: destructive
- params: `folder_id:int` — folder id to delete
- telegram API: `messages.GetDialogFiltersRequest`; `messages.UpdateDialogFilterRequest(id=folder_id, filter=None)` (gotd: MessagesUpdateDialogFilter with Filter unset)
- returns: plain text "Folder '<title sanitized>' (ID N) deleted. Chats are preserved." / "Cannot delete system folder (ID N). Only custom folders can be deleted." (id<2) / "Folder with ID N not found (may already be deleted)."
- notes: ensure_connected; works for private and shared folders (leaving shared chatlist chats is NOT done).

### reorder_folders
- class: destructive
- params: `folder_ids:List[int]` — complete list of folder ids in desired order
- telegram API: `messages.GetDialogFiltersRequest`; `messages.UpdateDialogFiltersOrderRequest(order=folder_ids)` (messages.updateDialogFiltersOrder)
- returns: plain text "Folders reordered: [ids]" / "Folder ID N not found. Use list_folders..." / "All folder IDs must be included. Missing: {ids}"
- notes: must contain exactly the set of existing DialogFilter+Chatlist ids (default id 0 excluded); ensure_connected.

### get_chatlist_invite
- class: read
- params: `link:str` — bare slug, https://t.me/addlist/<slug> (also telegram.me, www, http, trailing / ? #), or tg://addlist?slug=<slug>
- telegram API: `chatlists.CheckChatlistInviteRequest(slug)` (chatlists.checkChatlistInvite) -> `chatlists.ChatlistInvite` or `chatlists.ChatlistInviteAlready`
- returns: plain text lines. Not added: "Shared folder '<title>' (not added yet)" + "Chats (n):" list; already added: "Shared folder already added (folder ID: N)" + "Already joined (n):" and "Not joined yet (n):" lists. Each item "- <kind user|bot|group|supergroup|channel> | <name> | @username or - | <marked id>"; unknown peers "unknown | - | - | <id>"; "(k more hidden by the chat allowlist)" when filtered
- notes: slug regex [A-Za-z0-9_-]+; bad link -> "Error: link is not a valid shared folder slug or t.me/addlist link.". Does not join. Error mapping: INVITE_SLUG_EXPIRED -> "Error: the shared folder invite has expired or was revoked."; other INVITE_SLUG* -> "Error: the shared folder invite slug is invalid or empty.". Names/usernames sanitized.

## groups

Shared conventions in this module: "basic group" = Telethon `Chat` (`types.Chat`); "supergroup/channel" = Telethon `Channel` (megagroup flag distinguishes supergroup from broadcast). `messages.*` basic-group requests always take the positive `entity.id`, never the marked `-id`. `format_tool_result(records)` = JSON string `{"results":[...]}`. Errors via log_and_format_error unless noted.

### create_group
- class: destructive
- params: `title:str` — group title; `user_ids:List[int|str]` — users to add (IDs/usernames)
- telegram API: `messages.CreateChatRequest(users, title)` (`messages.createChat`); fallback `client.get_dialogs(limit=5)` (BotMethodInvalidError tolerated)
- returns: plain text `Group created with ID: <marked id>`; result probed in order: `result.chats[0]` -> `result.chat` -> `result.chat_id` (raw) -> after 1s sleep, first recent dialog whose title == title; else `Group created successfully. Please check your recent chats for '<title>'.`
- notes: creates a BASIC group (not a supergroup) despite docstring. Every user resolved first; any failure -> `Error: Could not find a requested user.`; empty list -> `Error: No valid users provided`. PEER_FLOOD in error -> `Error: Cannot create group due to Telegram limits. Try again later.` flood: channel_lifecycle.

### invite_to_group
- class: destructive
- params: `group_id:int|str` — target group/channel; `user_ids:List[int|str]` — users to invite
- telegram API: Channel -> `channels.InviteToChannelRequest(channel, users)` (`channels.inviteToChannel`, returns `messages.InvitedUsers`); basic Chat -> per user `messages.AddChatUserRequest(chat_id=entity.id, user_id, fwd_limit=100)` (`messages.addChatUser`)
- returns: plain text `Successfully invited N users to <title>` + optional suffixes ` (K already a participant)`, ` (failed: <id>: <ErrName>; ...)` (basic only), ` (not added: id1, id2)` (from `missing_invitees`)
- notes: Channel count: N = number of user ids in `MessageActionChatAddUser` service messages in `result.updates.updates`; if no such adds but updates exist, N = len(users) - len(missing); already = len(users) - N - missing. Basic group: per-user UserAlreadyParticipant counts as already; UserNotMutualContact/UserPrivacyRestricted collected as failures (non-fatal). Unresolvable user (ValueError) -> `Error: A requested user could not be found.` Top-level UserNotMutualContactError / UserPrivacyRestrictedError mapped to fixed error strings. flood: admin_action.

### leave_chat
- class: destructive
- params: `chat_id:int|str` — group/channel to leave
- telegram API: Channel -> `channels.LeaveChannelRequest` (`channels.leaveChannel`); basic Chat -> `messages.DeleteChatUserRequest(chat_id=entity.id, user_id=<self InputPeer>)` (`messages.deleteChatUser`), retry once with `user_id=me.id` on failure
- returns: plain text `Left channel/supergroup <title> (ID: <chat_id>).` or `Left basic group <title> (ID: <chat_id>).`
- notes: user entity -> user_message `Error: chat_id must be a group or channel, not a user.` Errors containing "invalid" and "chat" rewrapped with a hint message. flood: channel_lifecycle.

### get_participants
- class: read
- params: `chat_id:int|str` — group/channel; `page:int=1` — 1-indexed page; `page_size:int=200` — 1..1000
- telegram API: `client.iter_participants(chat_id, limit=skip+page_size+1)` (`channels.getParticipants` / `messages.getFullChat` for basic groups)
- returns: `format_tool_result([{id, name, username?}])` + appended text `\n\nPage P (showing N participants)` and ` — more results available on page P+1` when an extra participant was seen; empty page -> `{"results": []}` with no footer
- notes: errors raised as MCP errors (ToolError), incl. validation: `page must be at least 1.` / `page_size must be between 1 and 1000 participants per request.` (prefix VALIDATION-001). Pagination by skipping prefix (no offset); explicit stop after page_size+1 because basic groups may ignore limit. If chat blocklist enabled, chat_id resolved to entity first. name = person_name sanitized.

### create_channel
- class: destructive
- params: `title:str` — title; `about:str=""` — description; `megagroup:bool=False` — True creates a supergroup, False a broadcast channel
- telegram API: `channels.CreateChannelRequest(title, about, megagroup)` (`channels.createChannel`)
- returns: plain text `Channel '<title>' created with ID: <result.chats[0].id>` (RAW positive channel id, not marked -100 form)
- notes: no validate_id. flood: channel_lifecycle.

### upgrade_group_to_supergroup
- class: destructive
- params: `chat_id:int|str` — basic group id or username
- telegram API: `messages.MigrateChatRequest(chat_id=entity.id)` (`messages.migrateChat`)
- returns: plain text `Group '<title>' upgraded to supergroup with ID: <marked -100 id>`; fallbacks described below
- notes: pre-checks: Channel megagroup -> `Chat X is already a supergroup (ID: <marked>).`; broadcast Channel -> `Error: chat X is a broadcast channel, not a basic group.`; non-Chat -> `Error: chat X is not a basic group.`; Chat with `migrated_to.channel_id` -> `...was already upgraded to supergroup with ID: -100<id>` (computed as -1000000000000 - channel_id). After migrate: first `Channel` in result.chats -> marked id; else any chat with migrated_to; else message telling caller to call again. ChatAdminRequiredError -> `Error: only the group creator can upgrade it to a supergroup.` Irreversible. flood: channel_lifecycle.

### edit_chat_title
- class: destructive
- params: `chat_id:int|str` — chat; `title:str` — new title
- telegram API: Channel -> `channels.EditTitleRequest` (`channels.editTitle`); basic Chat -> `messages.EditChatTitleRequest(chat_id=entity.id, title)` (`messages.editChatTitle`)
- returns: plain text `Chat <chat_id> title updated to '<title>'.`
- notes: other entity types -> `Cannot edit title for this entity type (<type>).` flood: admin_action.

### edit_chat_photo
- class: destructive
- params: `chat_id:int|str` — chat; `file_path:str` — local image path
- telegram API: `client.upload_file` (`upload.saveFilePart`), then Channel -> `channels.EditPhotoRequest(channel, photo=InputChatUploadedPhoto(file))` (`channels.editPhoto`); basic Chat -> `messages.EditChatPhotoRequest(chat_id=entity.id, photo=InputChatUploadedPhoto)` (`messages.editChatPhoto`)
- returns: plain text `Chat <chat_id> photo updated from <safe_path>.`; path error string returned as-is
- notes: uses MCP roots; path via _resolve_readable_file_path(tool_name="edit_chat_photo"). Other entity types -> `Cannot edit photo for this entity type (...)`. [local-file] flood: admin_action.

### edit_chat_about
- class: destructive
- params: `chat_id:int|str` — chat; `about:str` — description (Telegram limit 255 chars)
- telegram API: `messages.EditChatAboutRequest(peer=entity, about)` (`messages.editChatAbout`) — same call for basic groups and channels
- returns: plain text `Chat <chat_id> description updated.`
- notes: ChatAboutNotModified -> `Chat X description is already set to the requested value.`; ChatAboutTooLong -> `Error: description exceeds Telegram's 255 character limit.`; ChatAdminRequired -> `Error: admin rights required to edit the chat description.` No local length check. flood: admin_action.

### delete_chat_photo
- class: destructive
- params: `chat_id:int|str` — chat
- telegram API: Channel -> `channels.EditPhotoRequest(channel, photo=InputChatPhotoEmpty())`; basic Chat -> `messages.EditChatPhotoRequest(chat_id=entity.id, photo=InputChatPhotoEmpty())`
- returns: plain text `Chat <chat_id> photo deleted.`
- notes: other entity types -> `Cannot delete photo for this entity type (...)`. flood: admin_action.

### promote_admin
- class: destructive
- params: `group_id:int|str` — group/channel; `user_id:int|str` — user; `rights:dict=None` — optional map of ChatAdminRights field -> bool
- telegram API: basic Chat -> `messages.EditChatAdminRequest(chat_id=chat.id, user_id=InputUser, is_admin=True)` (`messages.editChatAdmin`); Channel -> `channels.EditAdminRequest(channel, user_id, admin_rights=ChatAdminRights(...), rank="Admin")` (`channels.editAdmin`)
- returns: plain text `Successfully promoted user <user_id> to admin in <title>`; basic-group variant appends ` (a basic group has one admin level, so rights were not applied).`
- notes: ChatAdminRights built with exactly these 12 fields, each `rights.get(name, default)`: change_info=True, post_messages=True, edit_messages=True, delete_messages=True, ban_users=True, invite_users=True, pin_messages=True, add_admins=False, anonymous=False, manage_call=True, manage_topics=True, other=True. Empty/None rights -> same defaults. Unknown keys in `rights` ignored; other ChatAdminRights fields (e.g. post_stories/edit_stories/delete_stories, manage_direct_messages) never set (false). Rank always hard-coded "Admin". Basic group ignores `rights`. UserNotMutualContactError -> fixed error string. flood: admin_action.

### demote_admin
- class: destructive
- params: `group_id:int|str` — group/channel; `user_id:int|str` — admin to demote
- telegram API: basic Chat -> `messages.EditChatAdminRequest(chat_id=chat.id, user_id=InputUser, is_admin=False)`; Channel -> `channels.EditAdminRequest(channel, user_id, admin_rights=ChatAdminRights(all 12 fields False), rank="")`
- returns: plain text `Successfully demoted user <user_id> from admin in <title>`
- notes: the 12 fields are the same set as promote_admin, all False (an all-empty ChatAdminRights). UserNotMutualContactError -> fixed error string. flood: admin_action.

### ban_user
- class: destructive
- params: `chat_id:int|str` — supergroup/channel; `user_id:int|str` — user to ban
- telegram API: `channels.EditBannedRequest(channel, participant=user, banned_rights=ChatBannedRights(...))` (`channels.editBanned`)
- returns: plain text `User <user_id> banned from chat <title> (ID: <chat_id>).`
- notes: basic Chat -> returns BASIC_GROUP_NO_BANS: `Error: chat_id is a basic group, which has no ban list. Use remove_user to remove a member, or convert the group to a supergroup first.` (checked before resolving user). ChatBannedRights: until_date=None (forever) and True for view_messages, send_messages, send_media, send_stickers, send_gifs, send_games, send_inline, embed_links, send_polls, change_info, invite_users, pin_messages (newer fields like send_photos/send_videos/manage_topics etc. left unset). UserNotMutualContactError -> fixed string. flood: admin_action.

### unban_user
- class: destructive
- params: `chat_id:int|str` — supergroup/channel; `user_id:int|str` — user to unban
- telegram API: `channels.EditBannedRequest(channel, participant, banned_rights=ChatBannedRights(until_date=None, same 12 fields all False))`
- returns: plain text `User <user_id> unbanned from chat <title> (ID: <chat_id>).`
- notes: basic Chat -> BASIC_GROUP_NO_BANS. Lifts ban/restrictions entirely (does not re-add the user). UserNotMutualContactError -> fixed string. flood: admin_action.

### remove_user
- class: destructive
- params: `chat_id:int|str` — group/channel; `user_id:int|str` — member to remove
- telegram API: Channel -> `channels.GetParticipantRequest` (`channels.getParticipant`) membership check, then `channels.EditBannedRequest(banned_rights=ChatBannedRights(until_date=None, view_messages=True))`, sleep 0.5s, then `channels.EditBannedRequest(banned_rights=ChatBannedRights(until_date=None))` (all false = clear); basic Chat -> `messages.DeleteChatUserRequest(chat_id=chat.id, user_id=user)`
- returns: plain text `User <user_id> removed from chat <title> (ID: <chat_id>). No ban left in place.`
- notes: refuses self: `Error: remove_user cannot target the current account. Use leave_chat instead.` ChannelParticipantLeft or UserNotParticipant -> `Error: The user is not a member of this chat.`; ChannelParticipantBanned with left=True -> `Error: The user is already banned from this chat. Use unban_user to let them back in.` Eject+clear run under asyncio.shield (must not be cancelled halfway). If the clear step fails: `Error: The user was ejected, but clearing the ban afterwards failed, so they are currently BANNED from this chat. Call unban_user to lift the ban` + `.` or ` after waiting N seconds (Telegram rate limit; do NOT retry before then).` for FloodWait. ChatAdminRequired -> `Error: admin rights required to remove members from this chat.`; UserAdminInvalid -> `Error: Cannot remove this user - they are an admin. Demote them first (demote_admin).`; user entity as chat -> `Error: chat_id must be a group or channel, not a user.` flood: admin_action.

### set_default_chat_permissions
- class: destructive
- params: `chat_id:int|str` — chat; `send_messages:bool=True`; `send_media:bool=True`; `send_stickers:bool=True`; `send_gifs:bool=True`; `send_games:bool=True`; `send_inline:bool=True`; `embed_links:bool=True`; `send_polls:bool=True`; `change_info:bool=False`; `invite_users:bool=True`; `pin_messages:bool=False` — each True = ALLOW; `until_date:int=0` — unix expiry, 0 = permanent
- telegram API: `messages.EditChatDefaultBannedRightsRequest(peer=entity, banned_rights)` (`messages.editChatDefaultBannedRights`) — same for basic and supergroups
- returns: plain text `Default permissions for chat <chat_id> updated.`
- notes: each flag inverted into ChatBannedRights (field = not param) for exactly those 11 fields; until_date = None when 0. view_messages and newer granular fields not set. ChatAdminRequired -> `Error: admin rights required to change default permissions.`; ChatNotModified -> `Chat X default permissions unchanged (already matched).` flood: admin_action.

### toggle_slow_mode
- class: destructive
- params: `chat_id:int|str` — supergroup; `seconds:int=0` — 0 disables; Telegram accepts {0,10,30,60,300,900,3600}
- telegram API: `channels.ToggleSlowModeRequest(channel, seconds)` (`channels.toggleSlowMode`)
- returns: plain text `Slow mode disabled for chat X.` or `Slow mode enabled for chat X (interval: Ns).`
- notes: not Channel or not megagroup -> `Error: slow mode is only supported for supergroups.` seconds not validated locally. ChatAdminRequired -> `Error: admin rights required to toggle slow mode.` flood: admin_action.

### edit_admin_rights
- class: destructive
- params: `chat_id:int|str` — supergroup/channel; `user_id:int|str` — user; `rank:str=None` — custom title (max 16 chars); `change_info:bool=None`; `post_messages:bool=None`; `edit_messages:bool=None`; `delete_messages:bool=None`; `ban_users:bool=None`; `invite_users:bool=None`; `pin_messages:bool=None`; `add_admins:bool=None`; `anonymous:bool=None`; `manage_call:bool=None`; `manage_topics:bool=None`; `other:bool=None`; `mode:"replace"|"patch"="replace"`
- telegram API: `channels.EditAdminRequest(channel, user_id, admin_rights, rank)` (`channels.editAdmin`); patch also `channels.GetParticipantRequest` (InputPeerSelf when target is self)
- returns: plain text. replace: `Admin rights updated for user <user_id> in chat <chat_id>.` patch: `Admin rights patched for user <user_id> in <title>. Turned on: a, b. Turned off: c. Rank: 'old' -> 'new'.` (rank text `none` when empty) or `Nothing to change for user ... Nothing was sent.`
- notes: unknown mode -> `Error: unknown mode 'x'. Known modes: replace, patch.` REPLACE: ChatAdminRights with the 12 params as bool(value) (None -> False); other schema fields false; rank = rank or "" (omitted clears title); all False effectively demotes; no basic-group branch (Telegram errors). PATCH: only non-None flags are changes; no changes and rank None -> error; non-Channel -> `Error: mode="patch" works in supergroups and channels only.`; reads current participant: not participant -> `Error: <user_id> is / you are not in this chat...`; target creator (non-self) refused; non-admin -> refused (`Promote them with promote_admin first`); admin with participant.is_self -> `_NOT_CREATOR_SELF` error; self allowed only if ChannelParticipantCreator and only `anonymous` may change (+rank), else error listing fixed fields. Merge: before = every field of installed ChatAdminRights schema (all layer fields, not just the 12) from current admin_rights; after = before ∪ changes; all-false result refused (use demote_admin); diff computed and nothing sent if no change; sent rank = rank param (None keeps current). Errors: ChatAdminRequired -> `Error: you need admin rights (with 'add_admins') to modify admin rights.`; UserAdminInvalid -> `Error: cannot modify admin rights for this user (you may need to have promoted them originally).`; RightForbidden -> `Error: some of the requested rights are not allowed for your account or for this chat.` flood: admin_action.

### get_admins
- class: read
- params: `chat_id:int|str` — group/channel
- telegram API: basic Chat -> `messages.GetFullChatRequest(chat_id=chat.id)` (`messages.getFullChat`) and filter `full_chat.participants` for ChatParticipantCreator/ChatParticipantAdmin; else `client.get_participants(entity, filter=ChannelParticipantsAdmins())` (`channels.getParticipants` with `channelParticipantsAdmins`)
- returns: `format_tool_result([{id, name, username?}])`, or plain `No admins found.`
- notes: names sanitized (person_name).

### get_member_admin_status
- class: read
- params: `chat_id:int|str` — supergroup/channel; `user_id:int|str` — member
- telegram API: `channels.GetParticipantRequest(channel, participant)` (`channels.getParticipant`)
- returns: `format_tool_result([{chat_id, user_id, role, rank, admin_rights:{<every ChatAdminRights field of installed schema>: bool}}])` (chat_id/user_id echo the input; rank sanitized or null)
- notes: role: ChannelParticipantCreator -> creator; ChannelParticipantAdmin -> admin; None (UserNotParticipant) or ChannelParticipantLeft -> not-participant; ChannelParticipantBanned -> banned if banned_rights.view_messages, else not-participant if left else restricted; anything else -> member. Non-Channel -> `Error: get_member_admin_status supports only supergroups and channels. Basic groups do not have per-admin rights.` ChatAdminRequired -> `Error: you need admin rights in this chat to inspect its members.`

### get_banned_users
- class: read
- params: `chat_id:int|str` — supergroup/channel
- telegram API: `client.get_participants(entity, filter=ChannelParticipantsKicked(q=""))` (`channels.getParticipants` with `channelParticipantsKicked`)
- returns: `format_tool_result([{id, name, username?}])` or plain `No banned users found.`
- notes: basic Chat -> `No banned users: a basic group has no ban list.` Restricted-but-not-banned users are NOT listed (Kicked filter only).

### get_invite_link
- class: write
- params: `chat_id:int|str` — group/channel
- telegram API: `messages.ExportChatInviteRequest(peer=entity)` (`messages.exportChatInvite`) -> fallback `client.export_chat_invite_link(entity)` (same RPC) -> fallback `messages.GetFullChatRequest(chat_id=entity.id)` reading `full_chat.invite_link` (works only for basic groups)
- returns: plain text: the link string (`result.link`), or `No invite link available.` / `Could not retrieve invite link for this chat.`
- notes: with_account(readonly=True) though it creates a new invite link (not idempotent). Each fallback failure only logged. No flood category.

### join_chat_by_link
- class: destructive
- params: `link:str` — invite link (t.me/+HASH, t.me/joinchat/HASH) or bare hash
- telegram API: `messages.CheckChatInviteRequest(hash)` (`messages.checkChatInvite`), then `messages.ImportChatInviteRequest(hash)` (`messages.importChatInvite`)
- returns: plain text `Successfully joined chat: <title>` / `Joined chat via invite hash.` / `You are already a member of this chat: <title>`
- notes: hash = last path segment with leading `+` stripped. If check returns ChatInviteAlready (has `.chat`) -> already-member message without joining. Blocklisted chat -> neutral text without title (`Already a member of this chat.` / `Joined chat via invite hash.`). Error substring mapping: "expired" -> `The invite hash has expired and is no longer valid.`; "invalid" -> `The invite hash is invalid or malformed.`; "already"+"participant" -> `You are already a member of this chat.` No validate_id. flood: channel_lifecycle.

### export_chat_invite
- class: write
- params: `chat_id:int|str` — group/channel
- telegram API: `messages.ExportChatInviteRequest(peer=entity)` -> fallback `client.export_chat_invite_link(entity)`
- returns: plain text link string
- notes: same as get_invite_link minus the GetFullChat fallback; second failure -> log_and_format_error. with_account(readonly=True). flood: admin_action.

### import_chat_invite
- class: destructive
- params: `hash:str` — invite hash (leading `+` stripped)
- telegram API: `messages.CheckChatInviteRequest(hash)`, then `messages.ImportChatInviteRequest(hash)`
- returns: plain text, same messages as join_chat_by_link
- notes: same flow as join_chat_by_link but takes a bare hash (no URL parsing) and adds error mappings: "admin" -> `Cannot join this chat - requires admin approval.`; "too much"/"too many" -> `Cannot join this chat - it has reached maximum number of participants.` flood: channel_lifecycle.

### get_recent_actions
- class: read
- params: `chat_id:int|str` — supergroup/channel
- telegram API: `channels.GetAdminLogRequest(channel=chat_id, q="", events_filter=None, admins=[], max_id=0, min_id=0, limit=20)` (`channels.getAdminLog`)
- returns: JSON string (indent 2): list of raw `ChannelAdminLogEvent.to_dict()` objects with all string values sanitized (sanitize_dict); or plain `No recent admin actions found.`
- notes: fixed last 20 events, no filters. chat_id passed raw unless chat blocklist enabled (then resolved). Go port must define its own JSON for admin log events (Telethon to_dict shape: `_` type names).

## media

### send_file
- class: destructive
- params: `chat_id:int|str`; `file_path:str|list[str]` — one path, or list of 2-10 paths -> album (delegates to the same album helper as send_album); `caption:str=None`; `topic_id:int=None` — forum topic / reply_to; `schedule_date:str|int=None` — ISO-8601 or Unix ts, naive = UTC; `force_document:bool=False` — send as document (uncompressed), applies to every album item; `parse_mode:str=None` — html | md/markdown | plain; omitted = client default Markdown; `custom_emojis:list[{emoji,id}]=None` — turns standalone fallback emoji in a plain caption into custom emoji entities; `silent:bool=False`; `file_name:str=None` — displayed file name (single file only)
- telegram API: `client.send_file(entity, path, caption, reply_to=topic_id, schedule=dt, force_document?, attributes?, parse_mode?/formatting_entities?, silent)` -> upload.saveFilePart/saveBigFilePart + messages.sendMedia (sendMultiMedia for albums); scheduled via schedule_date field
- returns: plain text "File sent to chat <chat_id> from <path>." or "File from <path> scheduled for <iso> in chat <chat_id>.", then a line "MessageIDs: [<id>]" (JSON list; omitted if empty)
- notes: list + file_name -> "file_name applies to a single file, not to a media group.". Caption rules (shared helper): parse_mode together with custom_emojis -> "custom_emojis needs plain-text messages (leave parse_mode unset)."; rich modes (rich, rich_md, rich_markdown, rich_html) -> "parse_mode='<x>' is not supported for file captions. Use 'md', 'html' or 'plain'."; custom_emojis without caption -> "custom_emojis needs a caption."; custom_emojis -> formatting_entities (MessageEntityCustomEmoji); 'plain' -> parse_mode=None; parse_mode/entities only passed when caller set them. Video attributes: unless force_document, if mime guessed video/*, MP4/MOV boxes are parsed (moov -> mvhd duration/timescale; first trak -> tkhd width/height, swapped when display matrix a==0 && d==0 i.e. 90/270 rotation) -> DocumentAttributeVideo(w,h,duration=round(dur/timescale), supports_streaming=True); parse failure -> Telethon defaults. file_name appends DocumentAttributeFilename. Path via _resolve_readable_file_path (tool send_file, 200 MB). Uses MCP roots. flood: send. [local-file]

### send_album
- class: destructive
- params: `chat_id:int|str`; `file_paths:list[str]` — 2-10 paths; `caption:str=None` — shown on first item; `topic_id:int=None`; `schedule_date:str|int=None`; `parse_mode:str=None`; `custom_emojis:list[{emoji,id}]=None`; `silent:bool=False`
- telegram API: `client.send_file(entity, [paths], ...)` -> messages.sendMultiMedia; when any file is a video with parsed attributes: per file `client.upload_file` then InputMediaUploadedDocument(file, mime, attributes=[DocumentAttributeFilename(basename), DocumentAttributeVideo], nosound_video=True) for videos, InputMediaUploadedPhoto for image/*, InputMediaUploadedDocument(filename attr) otherwise, then send_file(media list)
- returns: plain text "Album sent to chat <chat_id> with <n> files." or "Album of <n> files scheduled for <iso> in chat <chat_id>.", then "MessageIDs: [ids in file order]"
- notes: non-list -> "file_paths must be a list of file paths."; count outside 2..10 -> "Albums must contain between 2 and 10 files.". Same caption/schedule validation as send_file; no force_document param here (send_file's list form has it; with force_document the video rebuild is skipped). Each path resolved with tool name "send_file" limits. Uses MCP roots. flood: send. [local-file]

### edit_message_media
- class: destructive
- params: `chat_id:int|str`; `message_id:int`; `file_path:str` — replacement file; `caption:str=None` — None keeps current caption+entities, "" clears; `parse_mode:str=None`
- telegram API: `client.get_messages(entity, ids=message_id)` (channels.getMessages/messages.getMessages); `client.edit_message(entity, message_id, caption, file=path, attributes?, parse_mode/formatting_entities)` -> upload + messages.editMessage with media
- returns: plain text "Media in message <id> replaced."
- notes: missing message -> "Message <id> not found in chat <chat_id>."; MessageNotModified -> "Message <id> not modified: the media and caption are unchanged.". caption None -> reuse current.message with parse_mode=None + current.entities (read-then-edit race documented). Explicit caption uses send_file caption rules (no custom_emojis). Video attributes as send_file. For albums message_id picks one item. Path via _resolve_readable_file_path (edit_message_media, 200 MB). Uses MCP roots. No flood category. [local-file]

### download_media
- class: destructive
- params: `chat_id:int|str`; `message_id:int`; `file_path:str=None` — target under allowed roots; default `<first_root>/downloads/telegram_<chat_id>_<message_id>_<unix>_<uuidhex>` (or `<first_root>/` if root is already a downloads dir); `media_id:int|str=None` — pick one embedded media of a rich (block-format) post, compared as string; `include_metadata:bool=False` — return JSON metadata
- telegram API: `client.get_messages(entity, ids)`; `client.download_media(target, file=tmp, progress_callback)` (upload.getFile, incl. CDN/file DC migration)
- returns: plain text "Media downloaded to <path>." (+ " From another machine, fetch it from <url> (expires in an hour)." when a signed link exists); include_metadata -> JSON {path, original_filename (DocumentAttributeFilename or null), size_bytes, sha256, download_url?}
- notes: explicit blocklist check before and after resolving -> "Message data is restricted by TELEGRAM_BLOCKED_CHAT_IDS."; entity.noforwards -> "Saving media from this Telegram chat is restricted."; msg.noforwards or media ttl_seconds>0 -> "Saving this Telegram attachment is restricted.". No msg.media: uses rich_message media (rich_message.blocks resolved against rich_message.photos/documents), media_id filter -> "No rich media with id <x> in message <id>."; media_id with regular media -> error telling to omit it. Size limit 200 MB (MAX_FILE_BYTES download_media) checked on declared size, during download (progress callback aborts) and after -> "Media is too large for download_media (limit: <n> bytes)." Downloads into a temp dir next to target, then os.replace to target with Telethon's chosen extension (re-validated path); include_metadata also checks size == Document.size. Download URL = media_links.download_url (HMAC-signed `/media/<rel>?expires&sig`, 1 h TTL, only inside first server root, only if TELEGRAM_MEDIA_BASE_URL). Uses MCP roots. [local-file] [http-media-links]

### send_voice
- class: destructive
- params: `chat_id:int|str`; `file_path:str` — .ogg/.opus file; `topic_id:int=None`; `silent:bool=False`
- telegram API: `client.send_file(entity, path, voice_note=True, reply_to=topic_id, silent)` -> messages.sendMedia with InputMediaUploadedDocument + DocumentAttributeAudio(voice=True)
- returns: plain text "Voice message sent to chat <chat_id> from <path>." + "MessageIDs: [id]"
- notes: requires guessed mime non-null and (audio/ogg or name ends .ogg/.opus) else "Voice file must be .ogg or .opus format.". Path via _resolve_readable_file_path (send_voice: ext .ogg/.opus, 100 MB). Uses MCP roots. flood: send. [local-file]

### upload_file
- class: destructive
- params: `file_path:str` — path under allowed roots
- telegram API: `client.upload_file(path)` (upload.saveFilePart / upload.saveBigFilePart) -> InputFile/InputFileBig
- returns: JSON (indent 2) {path, name, size, md5_checksum (null for big files)}
- notes: only uploads the parts; nothing is sent and the returned handle is not reusable by other tools (file_id is not returned). Path limits: upload_file 200 MB. Uses MCP roots. flood: send. [local-file]

### get_media_info
- class: read
- params: `chat_id:int|str`; `message_id:int`
- telegram API: `client.get_messages(entity, ids=message_id)`
- returns: plain text: Python str() of msg.media (Telethon TL repr); for rich posts without msg.media, str() of each resolved rich media object joined by newlines
- notes: no message or no media -> "No media found in the specified message."; message outside allowed forum topics -> topic refusal. The repr format is Telethon-specific; Go port should emit an equivalent dump (e.g. gotd's String()/JSON). Topic-aware.

### get_sticker_sets
- class: read
- params: none
- telegram API: `messages.GetAllStickersRequest(hash=0)` (messages.getAllStickers)
- returns: JSON array (indent 2) of sanitized set titles only (strings)
- notes: installed sticker sets of the account; no ids/short names returned. Errors via log_and_format_error.

### send_sticker
- class: destructive
- params: `chat_id:int|str`; `file_path:str` — .webp file; `topic_id:int=None`; `silent:bool=False`
- telegram API: `client.send_file(entity, path, force_document=False, reply_to=topic_id, silent)` -> upload + messages.sendMedia (Telethon marks .webp as sticker document)
- returns: plain text "Sticker sent to chat <chat_id> from <path>." (no MessageIDs line)
- notes: extension enforced only via the path allowlist (send_sticker: .webp, 10 MB). Uses MCP roots. flood: send. [local-file]

### get_gif_search
- class: read
- params: `query:str`; `limit:int=10`
- telegram API: `client.get_messages(None, limit=max(limit,0), search=query, filter=InputMessagesFilterGif())` -> messages.searchGlobal with filter inputMessagesFilterGif (searches GIFs in the account's own chats, not the @gif inline bot)
- returns: JSON array (indent 2) of document ids (ints); "[]" when none
- notes: caches InputDocument (id, access_hash, file_reference) per (account, doc id) in a process-local map so send_gif can reuse it. Only messages whose media.document.id is an int.

### send_gif
- class: destructive
- params: `chat_id:int|str`; `gif_id:int` — document id from get_gif_search or a saved GIF; `topic_id:int=None`; `silent:bool=False`
- telegram API: InputDocument from the get_gif_search cache, else `messages.GetSavedGifsRequest(hash=0)` (messages.getSavedGifs) scanned for the id; `client.send_file(entity, InputDocument, reply_to=topic_id, silent)` -> messages.sendMedia(InputMediaDocument)
- returns: plain text "GIF sent to chat <chat_id>." + "MessageIDs: [id]"
- notes: non-int gif_id -> "gif_id must be a Telegram document ID (integer), not a file path. Use get_gif_search to find IDs."; unknown -> "GIF <id> is unknown to this session. Run get_gif_search first and use an ID from its result.". Cache key includes account. flood: send.

### list_photos
- class: read
- params: `chat_id:int|str` — user/group/channel; `source:str="avatars"` — "avatars" | "messages" (case-insensitive, empty -> avatars); `limit:int=20`
- telegram API: avatars of a User -> `photos.GetUserPhotosRequest(user_id, offset=0, max_id=0, limit)` (photos.getUserPhotos); avatars of chat/channel -> `client.get_messages(entity, limit, filter=InputMessagesFilterChatPhotos())` (messages.search, MessageActionChatEditPhoto.photo); messages -> `client.get_messages(entity, limit, filter=InputMessagesFilterPhotos())` (messages.search)
- returns: JSON (indent 2) {chat_id (marked), type (entity type), source, count, photos: [{id, date, is_current, caption?}]}; id = photo_id for avatars, message_id for messages
- notes: bad source -> "Unknown photo source. Expected one of: avatars, messages.". is_current = photo.id == entity.photo.photo_id (always false for messages). caption = message text, sanitized max 256 chars, only when non-empty. No image bytes transferred.

### open_photo
- class: read
- params: `chat_id:int|str`; `photo_id:int=None` — avatar id from list_photos; `message_id:int=None` — message id of a posted photo (takes precedence); `save_path:str=None` — also write a copy under allowed roots
- telegram API: message: `client.get_messages(entity, ids=message_id)` (must be MessageMediaPhoto); avatar: same listing as list_photos with depth 100 (photos.getUserPhotos or messages.search ChatPhotos) and match by id; `client.download_media(photo, file=bytes)` (largest size, upload.getFile)
- returns: Image (format jpeg) only (even when saved; no text)
- notes: both ids omitted -> current avatar (is_current) else first listed. Avatar id must be within the newest 100. Not found -> "No <avatars|messages> photo found for chat <chat_id> with id <id>." (or ending "." when no id); empty bytes -> "Download failed for photo <id>.". Topic check only for message_id when a topic allowlist applies. save default filename telegram_photo_<id>.jpg via _resolve_writable_file_path (tool open_photo). Uses MCP roots. Topic-aware. [local-file]

### get_photo_sheet
- class: read
- params: `chat_id:int|str`; `source:str="avatars"`; `limit:int=6` — capped at 12 tiles; `columns:int=None` — fixed column count (capped at tile count), default auto
- telegram API: same listing as list_photos; per photo `client.download_media(photo, file=bytes, thumb=<index>)` choosing the last PhotoSize with 0 < w <= 320, else full photo
- returns: list [text "<n> <source> photo(s) for <marked_id>, each cell labelled with the id open_photo accepts.", Image(jpeg collage)]
- notes: none listed -> "No <source> photos found for chat <chat_id>."; none downloaded -> "No <source> photos could be downloaded for chat <chat_id>.". Collage: cells 256x256 (image fit+centered, LANCZOS), 26 px black label strip with white id text (default font 15 px), background (24,24,24), auto columns = min(4, ceil(sqrt(n))), row-major, JPEG quality 88 optimized; undecodable tile -> blank cell. Pillow missing -> "Pillow is required to build contact sheets. Install it with `pip install pillow` or `uv sync`.". Not topic-aware. [PIL]

### view_video
- class: read
- params: `chat_id:int|str`; `message_id:int`; `start:float=None` — window start s (default 0); `end:float=None` — window end s (default duration); `max_frames:int=8` — clamped 1..16; `transcribe:bool=True`
- telegram API: `client.get_messages(entity, ids)`; `client.download_media(msg, file=<tmpdir>/video<ext>)`; for telegram engine on whole video notes: messages.transcribeAudio via cached transcription helper (polls while pending)
- returns: list: [text block, then per kept frame "frame <i> at <m:ss>" + Image(jpeg)]. Text: "<Video|Video note|Animation> <id>: <m:ss> long, WxH. Looking at a-b.", "<n> frame(s), <k> at picture changes, the rest evenly spaced; ...", "Note: ..." lines, "Speech: <note>.", "Timeline:" rows ("m:ss [frame i]" and "m:ss-m:ss <text>", time-sorted, frame before speech at equal time), optional "Speech without timestamps: <text>", final untrusted-content warning line
- notes: video = msg.video or msg.gif or file mime video/* else "Message <id> has no video, video note or animation."; no ffmpeg/ffprobe on PATH -> install hint; declared size > TELEGRAM_VIDEO_MAX_MB (default 200) -> refusal; resolution > 8192x4320 refused; unknown duration without end -> asks for end; window < 0.05 s -> "Empty window ...". One video at a time (global semaphore); respects the server tool timeout (TELEGRAM_TOOL_TIMEOUT_SECONDS minus 3 s margin; each ffmpeg step capped 60 s). ffmpeg/ffprobe run with `-protocol_whitelist file -format_whitelist <video formats>`. Pipeline: ffprobe (duration/size/streams; packet scan fallback for streamed WebM) -> scene detection (fps=4, scale 160, scene>0.3, showinfo pts_time; ~40% of remaining budget; failure -> even spacing note) -> pick_times (opening frame at start+min(0.5, 5% span), then cuts, then grid, farthest-first with min gap span/(2*max_frames)) -> grab_frame (JPEG, long edge <= 768, retry 0.5 s earlier) -> drop near-duplicates (16x16 greyscale mean abs diff < 2.5, PIL). Speech runs concurrently: no audio -> "no sound track"; TELEGRAM_TRANSCRIBE=off -> disabled note; engine = TELEGRAM_TRANSCRIBE_ENGINE (default groq): telegram only for whole video notes (else hint), needs Premium; groq/openai/whisper get ffmpeg-extracted 16 kHz mono FLAC of the window (capped at the engine's upload limit -> "above the <engine> upload limit" note), segment times offset by window start; note "<engine>; machine transcript, not a verbatim quote". Not cached. Topic-aware. [ffmpeg] [PIL] [transcription:groq/openai/whisper/telegram]

### inspect_document
- class: read
- params: `chat_id:int|str`; `message_id:int`
- telegram API: `client.get_messages(entity, ids)`; `client.download_media(msg, file=bytes)` (in memory)
- returns: Image (format sniffed from bytes: png/jpeg/gif/webp) for images; text "Contents of document '<name>' (<n> pages):\n\n--- Page i ---\n<text>..." for PDFs; raw decoded text for text files
- notes: type by mime or extension: image (image/* or .jpg/.jpeg/.png/.webp/.gif), pdf (application/pdf or .pdf), text (text/* or .txt/.csv/.json/.md/.log/.yaml/.yml/.xml/.html); others refused before download -> "File format '<name>' (<mime>) is not currently supported for direct text analysis.". No media -> "There is no attached document or media file in the specified message."; empty bytes -> "Failed to read the contents of the document."; unrecognized image bytes -> "...supported formats are JPEG, PNG, GIF and WebP."; PDF without text layer -> "Document '<name>' (<n> pages) does not contain a text layer (possibly a scanned image without OCR)."; PDF parse error -> log_and_format_error with user_message "Error reading PDF.". Text decoded UTF-8, fallback latin-1. No download size cap. PDF text via pypdf (Go needs a PDF text extractor). Topic-aware.

### prepare_upload
- class: write
- params: `filename:str` — name to store/send under (basename only, backslashes normalized)
- telegram API: none (local only; no account, not wrapped in @with_account)
- returns: JSON {url, file_path}: url = `<TELEGRAM_MEDIA_BASE_URL>/upload/<32hex>/<name>?expires=<unix+3600>&sig=<hmac>`, file_path = `<first_server_root>/uploads/<32hex>/<name>`
- notes: returns "prepare_upload needs TELEGRAM_MEDIA_BASE_URL, a server allowed root (TELEGRAM_ALLOWED_ROOTS) and a non-empty filename." when base URL/root missing or name empty/"."/".."/has control chars. Sweeps upload slot dirs older than 2 h first. Signature = HMAC-SHA256(per-process random 32-byte secret, "upload\n<rel>\n<expires>") hex; restart invalidates. Companion HTTP routes (custom routes, not tools): PUT /upload/<rel> streams body to <target>.part (exclusive create; 409 "Upload already in progress"; >200 MB -> 413; then rename; 201 JSON {file_path, size}; 404 if bad sig/expired/already exists/outside uploads dir); GET /media/<rel> serves signed download_media files (404 on invalid). Client then passes file_path to send_file/send_album/send_voice/send_sticker. [http-media-links] [local-file]

## messages (part 1)

Module constants: LINK_DOMAIN = env TELEGRAM_LINK_DOMAIN (default "t.me") for forward permalinks. JSON results use format_tool_result: `{"results": [records...], ...metadata}` (ensure_ascii=False, datetimes serialized ISO).

### Message record format (shared, defined once)

Two renderings of a Telethon message, both built from data already on the fetched message (no extra API calls except forum topic titles):

- JSON record (message_to_dict(msg, chat_id, forum)); empty fields omitted:
  `id`, `sender` (sanitized title or "first last", "Unknown"), `date`; `sender_id`; `username` (sender @username, sanitized); `out:true`; `text` (sanitized .message; if empty, text rebuilt from rich_message page blocks and `rich:true`); `custom_emojis` [{emoji, id-as-string}] deduped by document_id (from MessageEntityCustomEmoji + TextCustomEmoji nodes in rich blocks); `links` [{text,url}|{text,user_id}] from MessageEntityTextUrl/Url/MentionName/InputMessageEntityMentionName (texts cut by UTF-16 offsets from the raw text before sanitizing); `formatting` sorted snake_case entity kinds ("bold","text_url","blockquote"...); `media` label; `rich_media` [{type, id as string}] for block-format embedded photos/documents; `web_preview` {url, site_name, title, description}; `poll` {question, answers[]}; voice/video-note (only when no text): `duration`, and if cached transcript ready `transcript`, `transcript_source`, `transcript_note`="Machine transcript, not a verbatim quote.", or `transcript_status:"pending"`; `grouped_id` (album); `topic` (forum only); `reply_to`; `reply_quote` {text, offset} (partial-quote reply: reply_to.quote_text/quote_offset); `forwarded` {date, from_name, from_chat, from_username, from_chat_id, from_user, channel_post, post_author, post_link} or `true` if empty; `via_bot_id`; `edited` (edit_date); `pinned:true`; `engagement` {views, forwards, reactions(total count)}; `comments` (replies.replies count); `buttons` [flat inline button texts]; `link_urls` (entity urls + rich-block targets, deduped); `action` (service message class name, e.g. MessageActionPinMessage); `ttl_period`.
- Text line (format_message_line): `ID: <id> | <name> (@username) [id=<sender_id>] | Date: <date>` then optional parts `topic N`, `reply to N`, `quoting "<first 60 chars>…"`, a comma-joined flags part (`📎 <media label>`, `album:<grouped_id>`, `forwarded`, `edited`, `via_bot`, `pinned`, `buttons:<n>`, `service:<ActionClass>`), engagement `views:N, forwards:N, reactions:N`, `custom_emojis: <json>`, `links: <json>`, `rich` (text from rich blocks), and finally `| Message: <text with \n escaped>`; for no-text voice/video notes `voice M:SS`, `voice M:SS | transcript (<source>, not verbatim): ...` or `voice M:SS | transcript pending`; otherwise `[empty]`.
- Media label (get_media_label), checked in order: web_preview present -> "" (link preview is not an attachment); `sticker <alt>`; `photo`; `voice`; `video_note`; `video`; `audio`; `gif`; `document: <filename>`/`document`; `contact`; `geo`; `poll`; `media`; else rich-block kinds (single kind, or `rich photo, video`).
- Forum semantics: `reply_to` is suppressed when reply_to.forum_topic is set and reply_to_top_id is empty or equals reply_to_msg_id (that is only topic membership). `topic` = msg.id for MessageActionTopicCreate, else reply_to_top_id or reply_to_msg_id when forum_topic set, else 1 (General). Forum topic titles are added once per response: `topics` {"<id>": "<title>"} (sanitized), fetched via `messages.GetForumTopicsByIDRequest` (`messages.getForumTopicsByID`) with 5 s timeout, in-memory cache per chat, failed ids not retried for 600 s; cache dropped when a newer MessageActionTopicEdit/TopicCreate is seen.
- Topic-limited reads (_effective_read_topics): explicit topic_id must be positive int ("Error: topic_id must be a positive integer.") and inside the allowlist (else privacy refusal "Forum topic N ..." via log_and_format_error PRIVACY); a single non-General topic is read server-side via `reply_to=<topic>` (messages.getReplies), General/multiple topics are filtered client-side.
- post_link: `https://<LINK_DOMAIN>/<username>/<post>` or `https://<LINK_DOMAIN>/c/<abs(chat_id) % 10^10>/<post>`.

### get_messages
- class: read
- params: `chat_id:int|str` — chat ID/username; `page:int=1` — 1-indexed page; `page_size:int=20` — messages per page; `topic_id:int|str|None=None` — forum topic (1 = General); `message_ids:list[int]|None=None` — fetch exact IDs instead of a page
- telegram API: `client.get_messages(entity, limit, add_offset, [reply_to])` (messages.getHistory / messages.getReplies), `client.get_messages(entity, ids=...)` (messages.getMessages / channels.getMessages), messages.getForumTopicsByID for titles
- returns: plain text, one line per message (Message record format, text line), then optional `Topics: {json}` line and `Not found: [ids]` line; "No messages found for this page." or `Not found: [...]` when empty
- notes: topic-aware; explicit chat allowlist/blocklist re-check returns PRIVACY error. offset = (page-1)*page_size. message_ids path drops None results and messages outside allowed topics, listing them as Not found. Prefetches cached voice transcripts (transcription.prefetch_transcripts). flood: history. [transcription cache]

### send_message
- class: destructive
- params: `chat_id:int|str` — target chat; `message:str` — text; `parse_mode:str|None=None` — none/plain default, 'html', 'md'/'markdown', or rich modes 'rich'/'rich_md'/'rich_markdown'/'rich_html'; `format_date:str|None=None` — exact date substring to render as a date chip ('13/09', '13/09/2026', '13/09 17:00'); `custom_emojis:list[dict]|None=None` — [{"emoji": fallback, "id": document_id}]; `reply_to:int|None=None` — message id to reply to (or forum topic id); `silent:bool=False` — no notification
- telegram API: default `client.send_message(entity, message, parse_mode, reply_to, silent)` (messages.sendMessage); format_date/custom_emojis: raw `messages.SendMessageRequest` with entities `MessageEntityFormattedDate` / `MessageEntityCustomEmoji`, `InputReplyToMessage`, random_id; rich: raw `messages.SendMessageRequest(rich_message=make_rich_input(...))`
- returns: plain/entity sends: "Message sent successfully. message_id=<id>" (suffix omitted if id unknown); rich: JSON `{"sent": true, "rich": true, "message_id": id|null}`; no Premium: JSON `{"sent": false, "reason": "telegram_premium_required", "detail": ...}`
- notes: allowlist check -> PRIVACY error. parse_mode + custom_emojis -> "custom_emojis needs plain-text messages (leave parse_mode unset)."; parse_mode + format_date -> "format_date needs plain-text messages (leave parse_mode unset)." format_date: must be found in text, `D/M[/Y] [HH:MM]`, year defaults to current, local tz; flags short_date (2 parts) / long_date (3 parts) / short_time. custom_emojis: each entry exactly keys {emoji,id}; emoji must look like a single emoji (no letters/spaces); id positive int64 (int or digit string); every standalone occurrence (not inside a longer ZWJ/skin-tone/flag sequence) becomes an entity; missing fallback is an error; overlapping entities error "... overlap in the message text." Offsets in UTF-16 units. Rich modes check account Premium each call (account_is_premium) and on Premium RPC error. Message id taken from UpdateShortSentMessage.id or UpdateMessageID / updates[].message.id. flood: send.

### send_scheduled_message
- class: destructive
- params: `chat_id:int|str` — target chat; `message:str` — text; `schedule_date:str|int` — ISO-8601 string (naive = UTC, "Z" ok) or Unix timestamp; `parse_mode:str|None=None` — 'html', 'md'/'markdown', 'plain' (no parsing); omitted = client default Markdown; `topic_id:int|None=None` — forum topic (passed as reply_to); `silent:bool=False`
- telegram API: `client.send_message(entity, message, schedule=dt, silent, [reply_to], [parse_mode])` (messages.sendMessage with schedule_date)
- returns: plain text "Scheduled message <id> for <iso datetime> in chat <chat_id>."
- notes: rich parse modes refused: "parse_mode='<x>' is not supported for scheduled messages. Use 'md', 'html' or 'plain'." Date errors: "schedule_date could not be parsed. Use an ISO-8601 date/time or Unix timestamp." and "schedule_date must be in the future (got ..., now ...)." ChatAdminRequired / ScheduleDateTooLate / ScheduleDateInvalid -> log_and_format_error. NB: default parse_mode here is Markdown (unlike send_message which is plain). flood: send.

### get_scheduled_messages
- class: read
- params: `chat_id:int|str` — chat
- telegram API: `messages.GetScheduledHistoryRequest(peer, hash=0)` (messages.getScheduledHistory)
- returns: plain text: header "Scheduled messages in chat <chat_id> (<n>):" then lines `ID: <id> | Scheduled: <iso date> | Text: <sanitized text, max 100 chars, \n escaped>` plus optional ` | custom_emojis: <json>` and ` | links: <json>`; "No scheduled messages in chat <chat_id>." when empty
- notes: does not use the full Message record line format (no sender/media). flood: history.

### delete_scheduled_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_ids:list[int]` — scheduled message IDs
- telegram API: `messages.DeleteScheduledMessagesRequest(peer, id=message_ids)` (messages.deleteScheduledMessages)
- returns: plain text "Deleted <n> scheduled message(s) from chat <chat_id>."
- notes: empty list -> "message_ids must be a non-empty list." Does not verify ids exist. flood: history.

### list_inline_buttons
- class: read
- params: `chat_id:int|str` — chat or bot; `message_id:int|str|None=None` — message to inspect (digit strings accepted); omitted = latest message with buttons; `limit:int=20` — recent messages to scan when message_id omitted
- telegram API: `client.get_messages(entity, limit=limit)` or `client.get_messages(entity, ids=message_id)` (messages.getHistory / getMessages); keyboard parsed from reply_markup (ReplyInlineMarkup / ReplyKeyboardMarkup) via keyboards.keyboard_of
- returns: JSON `{"results": [button records], "message_id", "date", "keyboard": "inline"|"reply", ["placeholder", "single_use" for reply keyboards]}`; button record: `index` (flat, 0-based), `row`, `col`, `text` (sanitized, "<no text>"), `kind` (callback, url, url_auth, web_view, web_app, game, copy, text, request_phone, switch_inline, user_profile, request_poll, unknown, ...), `has_callback`, optional `url`, `requires_password`, `query`+`same_peer` (switch_inline), `copy_text`, `user_id`, `quiz`, `type` (unknown kind class name), style fields
- notes: non-numeric message_id string -> "message_id must be an integer." If a fetch by id returns no reply_markup, re-scans last 30 messages for the same id carrying it (Telethon drops markup in bot DMs). Errors: "No message with inline buttons found.", "Message <id> does not contain inline buttons." flood: history.

### press_inline_button
- class: destructive
- params: `chat_id:int|str` — chat or bot; `message_id:int|str|None=None` — target message; omitted = latest of last 20 with buttons; `button_text:str|None=None` — exact text, case-insensitive, trimmed; `button_index:int|None=None` — zero-based flat index
- telegram API: `messages.GetBotCallbackAnswerRequest(peer, msg_id, data=button.data)` or `(..., game=True)` for game buttons (messages.getBotCallbackAnswer)
- returns: JSON `{"results": [], "response": <bot answer text sanitized max 1024, or "Button pressed successfully.">, "alert": bool, ["url"]}`; when alert and message present, response gets suffix " Telegram displayed an alert to the user."
- notes: requires button_text or button_index ("Provide button_text or button_index to choose a button."); text match tried first, then index ("button_index out of range. Valid indices: 0-N."); not found lists "Button not found. Available buttons: [i] text, ...". Refusals (plain text, nothing pressed): url/url_auth/web_view/web_app -> "Selected button opens a URL instead of sending a callback: <url>"; copy -> returns copy text; reply-keyboard text button -> use send_message; callback requiring 2FA password -> refused; other non-callback kinds refused. RPC: BotResponseTimeout -> "The bot did not answer the button press in time...", DataInvalid -> "keyboard has probably changed. Call list_inline_buttons again.", MessageIdInvalid -> "Message <id> is no longer in this chat." flood: send.

### list_messages
- class: read
- params: `chat_id:int|str` — chat; `limit:int=20` — max messages; `search_query:str|None=None` — text search; `from_date:str|None=None` — YYYY-MM-DD inclusive (UTC midnight); `to_date:str|None=None` — YYYY-MM-DD inclusive (end of day UTC); `topic_id:int|str|None=None` — forum topic (1 = General)
- telegram API: `client.iter_messages(entity, search=..., offset_date=...)` (messages.search), `client.iter_messages(entity, offset_date, reverse=True, [reply_to])` (messages.getHistory / getReplies), `client.get_messages(entity, limit, [reply_to])`; messages.getForumTopicsByID for titles
- returns: JSON `{"results": [Message records], ["topics": {id: title}]}`; "No messages found matching the criteria." when empty
- notes: topic-aware. Bad dates -> "Invalid from_date format. Use YYYY-MM-DD." / "Invalid to_date format. Use YYYY-MM-DD." With search: walks newest->oldest, offset_date = to_date next midnight (server max_date), client-side skip > to_date, stop < from_date; topic filtered client-side (search ignores reply_to). Without search and with from_date: walks oldest->newest from from_date (reverse=True), stops past to_date; only to_date: walks backward from to_date+1µs. Prefetches cached voice transcripts. flood: history. [transcription cache]

### transcribe_voice
- class: read
- params: `chat_id:int|str` — chat; `message_id:int` — message with voice or video note; `engine:str|None=None` — "groq", "telegram", "openai" or "whisper"; default env TELEGRAM_TRANSCRIBE_ENGINE, else "groq"
- telegram API: `client.get_messages(entity, ids=message_id)`; telegram engine uses `messages.TranscribeAudioRequest` (messages.transcribeAudio, Premium, polls up to ~20 s, in transcription module); other engines download media to bytes (client.download_media / upload.getFile) and call external services
- returns: JSON string: success `{"transcribed": true, "cached": bool, "text", "source", "duration", "note": "Machine transcript, not a verbatim quote."}`; disabled `{"transcribed": false, "reason": "transcription_disabled"}`; pending `{"transcribed": false, "reason": "pending", "duration", "detail": "Telegram is still processing this recording. Retry shortly."}`; Premium missing (telegram engine) premium_required_result JSON
- notes: topic-aware; when a topic allowlist exists the message is fetched and checked before the cache can answer (privacy refusal "Message N ..."). Invalid engine -> "Invalid engine '<x>'. Use one of: 'groq', 'openai', 'telegram', 'whisper'." Cache keyed (chat_id, message_id, engine); a cached result from another engine is not reused. "Message N not found." / "Message N has no voice message or video note to transcribe." engine_config_error string returned for missing config (API keys/URL). transcribe_cached locks per (chat, msg, engine). Engine error -> log_and_format_error. No flood category. [transcription:groq/openai/whisper/telegram]

### get_message_context
- class: read
- params: `chat_id:int|str` — chat; `message_id:int` — central message; `context_size:int=3` — messages before and after
- telegram API: `client.get_messages(chat, limit=context_size, max_id=message_id, [reply_to])`, `client.get_messages(chat, ids=message_id)`, `client.get_messages(chat, limit=context_size, min_id=message_id, reverse=True, [reply_to])`, plus one `get_messages(ids=reply_id)` per message that is a real reply; messages.getForumTopicsByID
- returns: JSON `{"results": [Message records sorted by id, each + "is_target": bool and optional "replied_message": record|null], "chat_id", "target_message_id", ["topics"]}`
- notes: topic-aware: only the allowlist (no topic_id param) limits; central message outside allowed topics -> privacy refusal; replied messages outside allowed topics are omitted (replied_message record built without forum flag). "Message with ID N not found in chat X." flood: history.

### get_send_as
- class: read
- params: `chat_id:int|str` — destination chat
- telegram API: `channels.GetSendAsRequest(peer)` (channels.getSendAs)
- returns: JSON `{"results": [{"id": marked peer id, "name": sanitized title or first+last, "premium_required": bool}]}`
- notes: read-only, does not change the saved sender; uses resolve_input_entity. No flood category.

### set_default_send_as
- class: write
- params: `chat_id:int|str` — supergroup; `send_as:int|str` — "me" or ID/username of an allowed sender (from get_send_as)
- telegram API: `messages.SaveDefaultSendAsRequest(peer, send_as)` (messages.saveDefaultSendAs)
- returns: plain text "Default sender in chat <chat_id> set to <send_as | 'your own account'>."
- notes: both ids validated. Non-channel peer -> "Chat <id> has no send-as choice: Telegram offers it only in supergroups. Nothing changed." SendAsPeerInvalid -> "Telegram refused <send_as> as the sender in chat <id>: this account cannot post as it there. Call get_send_as to list the allowed senders. Nothing changed." Premium RPC error -> "Posting as <send_as> in chat <id> requires Telegram Premium on this account. Nothing changed." flood: admin_action.

### forward_message
- class: destructive
- params: `from_chat_id:int|str` — source chat; `message_id:int|list[int]` — single id or explicit list; `to_chat_id:int|str` — destination; `expand_album:bool=True` — single int expands to whole album; `topic_id:int|None=None` — destination forum topic (top_msg_id); `send_as:int|str|None=None` — sender peer; `drop_author:bool=False` — hide forward attribution; `silent:bool=False`
- telegram API: album detection via `client.get_messages(from, ids=message_id)` then `get_messages(ids=range(id-9, id+10))` matching grouped_id; plain path `client.forward_messages(to, ids, from)`; if topic_id/send_as/drop_author/silent set: raw `messages.ForwardMessagesRequest(from_peer, id, to_peer, top_msg_id, send_as, drop_author, silent)` (messages.forwardMessages)
- returns: plain text: "Message <id> forwarded from <from> to <to>." / "Album of <n> messages forwarded from <from> to <to> (auto-expanded from message <id>)." / "<n> messages forwarded from <from> to <to>."; raw path appends " Destination message IDs: [ids]" or "not returned by Telegram" (mapped via UpdateMessageID.random_id in request order)
- notes: topic_id must be positive int ("Error: topic_id must be a positive integer."). Source in TELEGRAM_BLOCKED_CHAT_IDS raises MCP ToolError "Forwarding from this chat is blocked by TELEGRAM_BLOCKED_CHAT_IDS." (checked before and after resolution). Album expansion only when >1 sibling found; no expansion for list input. No fallback to another sender/topic on error. flood: send.

### forward_messages
- class: destructive
- params: `from_chat_id:int|str` — source; `message_ids:list[int]` — ids to forward (>=1); `to_chat_id:int|str` — destination; `silent:bool=False`; `topic_id:int|None=None` — destination forum topic
- telegram API: `client.forward_messages(to, ids, from, silent)` or, with topic_id, raw `messages.ForwardMessagesRequest(from_peer, id, to_peer, top_msg_id, silent)`
- returns: plain text "<n> messages forwarded from <from> to <to>." ; with topic: "<n> messages forwarded from <from> to <to> (topic <t>). Destination message IDs: [ids]|not returned by Telegram."
- notes: empty list -> "Error: message_ids must contain at least one id."; bad topic -> "Error: topic_id must be a positive integer."; same blocked-source ToolError as forward_message. Single atomic call keeps album grouping. flood: send.

### edit_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — message to edit; `new_text:str` — replacement text; `parse_mode:str|None=None` — 'md'/'markdown', 'html', rich modes; omitted = Telethon default Markdown; `format_date:str|None=None` — date chip text; `custom_emojis:list[dict]|None=None` — as in send_message
- telegram API: `client.edit_message(entity, message_id, new_text, [parse_mode])` (messages.editMessage); format_date/custom_emojis: raw `messages.EditMessageRequest(peer, id, message, entities)`; rich: raw `messages.EditMessageRequest(..., rich_message=...)`
- returns: plain text "Message <id> edited."; rich: JSON `{"sent": true, "rich": true, "edited_message_id": id}` or `{"sent": false, "rich": true, "edited_message_id", "not_modified": true}`; Premium missing -> premium_required_result JSON
- notes: same plain-text conflict / format_date / custom_emojis validation as send_message. MessageNotModified -> "Message <id> not modified: the new text is the same as the current one." parse_mode passed only when set (omitting keeps Markdown; explicit None would disable parsing). No allowlist re-check beyond validate_id. flood: send.

### delete_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — message to delete
- telegram API: `client.delete_messages(entity, message_id)` (messages.deleteMessages with revoke, or channels.deleteMessages for channels); pre-check `client.get_messages(entity, ids=[id])` for non-channel peers
- returns: plain text "Message <id> deleted." or "Message <id> is not in chat <chat_id>; nothing was deleted."
- notes: for private chats/basic groups (shared account-wide id counter) refuses ids that do not belong to chat_id, since Telegram deletes by bare id; channels skip the check. Every outcome (deleted, refused: foreign message ID, error: <Type>) written to the audit log via record_audit_event. flood: send. [audit-log]

## messages (part 2)

Common: `format_tool_result(records, metadata)` = JSON string `{"results":[...], <metadata keys merged at top level>}`. Errors via log_and_format_error unless noted. "Standard message record" = `message_to_dict(msg, chat_id, forum)` (see messages part 1).

### delete_chat_history
- class: destructive
- params: `chat_id:int|str` — chat; `max_id:int=0` — delete up to this ID, 0 = all; `revoke:bool=False` — delete for both parties
- telegram API: `messages.DeleteHistoryRequest(peer, max_id, revoke)` (`messages.deleteHistory` -> gotd `MessagesDeleteHistory`, returns `messages.AffectedHistory` {pts, pts_count, offset})
- returns: plain text `Chat {chat_id} history cleared {for you|for both parties}: {pts_count} messages deleted (offset={offset}).`
- notes: single call only (does NOT loop while offset>0, so large histories may be only partially cleared). ChatAdminRequiredError -> "Cannot delete chat history: admin privileges are required."
- audit: record_audit_event(tool="delete_chat_history", revoke, extra={max_id[,pts_count,offset]}) with outcome `cleared {scope} (pts_count=N, offset=M)` | `refused: ChatAdminRequiredError` | `error: <ExceptionClassName>`.
- flood: channel_lifecycle

### delete_messages_bulk
- class: destructive
- params: `chat_id:int|str` — chat; `message_ids:List[int]` — IDs to delete; `revoke:bool=True` — both parties (ignored for channels)
- telegram API: pre-check `_ids_outside_chat`: for non-Channel entities `client.get_messages(entity, ids=...)` (messages.getMessages) and any ID returning None is "foreign"; then Channel -> `channels.DeleteMessagesRequest(channel, id)` (`ChannelsDeleteMessages`), else `messages.DeleteMessagesRequest(id, revoke)` (`MessagesDeleteMessages`)
- returns: plain text `Deleted {pts_count} of {len(ids)} messages from chat {chat_id}.`
- notes: all-or-nothing safety: if any ID is not in this chat (private/basic groups share a global message counter, delete is by bare ID) -> "Message(s) a, b are not in chat X; nothing was deleted." Channels skip the check (server-scoped). MessageIdInvalidError -> "Cannot delete messages: one or more message IDs are invalid."; ChatAdminRequiredError -> "Cannot delete messages: admin privileges are required."
- audit: tool="delete_messages_bulk", message_ids, revoke; outcomes `refused: foreign message IDs [..]` | `deleted N of M messages` (extra pts_count) | `refused: MessageIdInvalidError` | `refused: ChatAdminRequiredError` | `error: <ExceptionClassName>`.
- flood: send

### pin_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — message to pin; `notify:bool=False` — notify members (default silent)
- telegram API: `client.pin_message(entity, id, notify=notify)` -> `messages.updatePinnedMessage` (silent = !notify) (`MessagesUpdatePinnedMessage`)
- returns: plain text `Message {id} pinned in chat {chat_id}.`
- notes: no audit. flood: send

### unpin_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — message to unpin
- telegram API: `client.unpin_message(entity, id)` -> `messages.updatePinnedMessage(unpin=true)`
- returns: plain text `Message {id} unpinned in chat {chat_id}.`
- notes: flood: send

### unpin_all_messages
- class: destructive
- params: `chat_id:int|str` — chat
- telegram API: `messages.UnpinAllMessagesRequest(peer)` (`messages.unpinAllMessages` -> `MessagesUnpinAllMessages`; no top_msg_id passed, so not topic-scoped)
- returns: plain text `All messages unpinned in chat {chat_id}.`
- notes: ChatAdminRequiredError -> "Cannot unpin messages: admin privileges are required." Single call (does not loop on AffectedHistory.offset). flood: send

### send_typing
- class: write
- params: `chat_id:int|str` — chat; `seconds:float=5.0` — duration 0.5..45; `topic_id:Optional[int]=None` — forum topic (top_msg_id)
- telegram API: `messages.SetTypingRequest(peer, action=SendMessageTypingAction, top_msg_id)` repeated, then `SetTypingRequest(action=SendMessageCancelAction)` (`MessagesSetTyping`); calls made with flood_sleep_threshold=0
- returns: plain text `Typing requests accepted in chat {chat_id} for {seconds}s; indicator cleared.` or `Typing requests accepted, but clearing the indicator could not be confirmed.`
- notes: blocks for `seconds`. Refresh: ticks=ceil(seconds/4.0), interval=seconds/ticks; whole loop capped by 50s timeout, cancel request 3s timeout (cancel failure only logged). Validation: "seconds must be between 0.5 and 45." / "Error: topic_id must be a positive integer." Extra explicit allowlist check -> PRIVACY-category error. Process-wide in-flight set keyed (client, peer, topic_id): overlap -> "Error: a typing operation is already active for this chat/topic." Raises RuntimeError if server returns false for typing.
- flood: send

### mark_as_read
- class: destructive
- params: `chat_id:int|str` — chat
- telegram API: `client.send_read_acknowledge(entity)` -> `channels.readHistory` for channels/supergroups, else `messages.readHistory`, max_id=0 (= everything); mentions/reactions not cleared (Telethon defaults)
- returns: plain text `Marked all messages as read in chat {chat_id}.`
- notes: marks everything; flood: send

### mark_messages_read
- class: destructive
- params: `chat_id:int` — numeric (marked) chat ID only; `message_ids:List[StrictInt]` — unique processed message IDs; `dry_run:bool=False` — verify only
- telegram API: `messages.GetPeerDialogsRequest([InputDialogPeer])` (`MessagesGetPeerDialogs`) for dialog snapshot (read_inbox_max_id, unread_count, unread_mark, top_message); `client.iter_messages(peer, min_id=read_inbox_max_id, max_id=top_message+1)` (messages.getHistory); `client.send_read_acknowledge(peer, max_id=boundary)` (messages.readHistory / channels.readHistory)
- returns: JSON via format_tool_result, one record `{status: "already_read"|"ready"|"marked_read", chat_id, message_ids (sorted), read_through (after.read_inbox_max_id), unread_before, unread_after}`
- notes: errors raised as MCP errors (ToolError), validate_id raise_errors=True; with_account(returns_chat_data=True). Safety gate: boundary=max(ids); every unread INCOMING message <= boundary must be in the supplied set, and count of incoming unread seen must equal dialog.unread_count, else "Unread message N would also be marked read. No status changed." / "Could not match the supplied IDs to the unread history. No status changed." Refuses forum/monoforum ("This tool does not change read status in forum chats."), manual unread mark ("The chat was manually marked unread. Its status was preserved."), resolved id mismatch, duplicates/empty ("Provide at least one message ID with no duplicates."), ids outside 1..2^31-1. Re-reads dialog before write; if changed -> "The read status changed during verification. Check it before retrying." After write, if read_inbox_max_id < boundary -> "Telegram did not confirm that the supplied messages are read." Errors after write prefixed "Read status could not be confirmed. Check it before retrying."
- flood: send

### reply_to_message
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — message to reply to; `text:str` — reply text; `parse_mode:Optional[str]=None` — 'md'/'markdown','html', or rich modes 'rich'/'rich_markdown'/'rich_html'; `format_date:Optional[str]=None` — exact date substring to render as date chip; `custom_emojis:Optional[List[Dict]]=None` — [{emoji, id}] to turn plain emoji into custom emoji; `silent:bool=False` — no notification
- telegram API: rich -> `_send_rich` (Premium check, `messages.SendMessageRequest` with rich_message, reply_to=InputReplyToMessage); format_date/custom_emojis -> `messages.SendMessageRequest(peer, message, random_id, reply_to=InputReplyToMessage(reply_to_msg_id), entities, silent)` (`MessagesSendMessage`); else `client.send_message(entity, text, reply_to, parse_mode, silent)`
- returns: plain text `Replied to message {id} in chat {chat_id}.`; rich path returns JSON `{"sent":true,"rich":true,"message_id":N}` or premium refusal JSON `{"sent":false,"reason":"telegram_premium_required","detail":...}`
- notes: same helpers as send_message (part 1): `_plain_text_conflict` (custom_emojis/format_date require parse_mode unset -> "custom_emojis needs plain-text messages (leave parse_mode unset)."), `_plain_entities` (missing emoji/date text or overlapping spans -> error string). No audit. flood: send

### search_messages
- class: read
- params: `chat_id:int|str` — chat; `query:str` — text; `limit:int=20` — max results; `topic_id:int|str|None=None` — forum topic filter (1 = General)
- telegram API: no topic -> `client.get_messages(entity, limit, search=query)` (`messages.search` with InputMessagesFilterEmpty); topic -> `client.iter_messages(entity, search=query)` filtered client-side by topic until `limit` (`collect_allowed_topics`); `transcription.prefetch_transcripts`; `topics_for_messages` (forum topic titles)
- returns: JSON format_tool_result: results = standard message records (forum-aware: "topic"), metadata `topics` {id: title} when any
- notes: topic-aware. `_effective_read_topics`: explicit topic_id wins (must be >0, and within allowlist topics else privacy refusal), else allowlist topics. Search ignores reply_to so topic filtering is client-side (may scan much history). Sanitized. flood: history

### search_global
- class: read
- params: `query:str` — text; `page:int=1` — 1-based page; `page_size:int=20` — 1..100; `cursor:Optional[str]=None` — next_cursor from previous call (requires page=1)
- telegram API: `messages.SearchGlobalRequest(q, filter=InputMessagesFilterEmpty, offset_rate, offset_peer, offset_id, limit<=100)` (`MessagesSearchGlobal`) looped; uses msg `_finish_init` to attach sender/chat; `resolve_entity` only if blocklist has usernames
- returns: JSON format_tool_result: results = `{chat_name (sanitized title/first_name/id), chat_id (marked), ...standard message record}`; metadata `next_cursor` (string or null) and `exhausted` (bool). If page empty and no cursor: plain text "No messages found for this page."
- notes: cursor = urlsafe base64 JSON `{"q":query,"a":account or "","r":rate,"p":["user"|"channel"|"chat", id, access_hash]|null,"i":msg_id}`; mismatched query/account -> "cursor belongs to a different query or account"; bad -> "cursor is not a next_cursor from search_global". page N walks chunks from start (skip=(page-1)*page_size). Dedup by (peer_id,msg_id). Exhausted when: response is messages.Messages (not slice), next offset repeats, a chunk yields only already-seen, or 3 consecutive chunks of only MessageEmpty. Short slice is not end. next_rate from slice. Allowlist/blocklist and topic allowlist filtered per record (page may be shorter than page_size). Validation: "page must be 1 or more and page_size between 1 and 100", "pass cursor with page=1". No validate_id/flood decorator.

### get_history
- class: read
- params: `chat_id:int|str` — chat; `limit:int=100` — max messages; `topic_id:int|str|None=None` — forum topic thread
- telegram API: `client.get_messages(entity, limit)` (messages.getHistory) or with `reply_to=tid` (messages.getReplies -> `MessagesGetReplies`); `prefetch_transcripts`; `topics_for_messages`
- returns: JSON format_tool_result: standard message records (forum-aware), metadata `topics`
- notes: topic-aware. If chat is topic-limited by allowlist and topic_id None: one allowed topic -> used as default; several -> "Error: chat X is limited to forum topics a, b; pass one of them as topic_id." topic_id <=0 -> "Error: topic_id must be a positive integer."; topic not allowed -> privacy refusal. Results also filtered by `keep_allowed_topics`. flood: history

### get_pinned_messages
- class: read
- params: `chat_id:int|str` — chat
- telegram API: `client.get_messages(entity, filter=InputMessagesFilterPinned(), limit=100)` (`messages.search` with `InputMessagesFilterPinned`); fallback (import error) last 50 messages filtered by `.pinned`
- returns: JSON format_tool_result; NOT the standard record: each `{id, sender (get_sender_info), date, text (sanitized), custom_emojis?, links?, topic?, reply_to?, reply_quote?}`; metadata `topics`. Empty -> plain text "No pinned messages found in this chat."
- notes: max 100 (Telegram's pin limit). Not topic-aware decorator (no topic filtering). flood: history

### list_calls
- class: read
- params: `chat_id:Optional[int|str]=None` — only calls with this user; `from_date:Optional[str]=None` — YYYY-MM-DD UTC inclusive; `to_date:Optional[str]=None` — YYYY-MM-DD UTC inclusive; `limit:int=50` — 1..500
- telegram API: `messages.SearchRequest(peer=InputPeerEmpty or user, q="", filter=InputMessagesFilterPhoneCalls, min_date, max_date=to_date+1day, offset_id, limit<=100)` (`MessagesSearch`) paged by offset_id
- returns: JSON format_tool_result: records `{id, peer:{id, name (sanitized), username?, phone?}, date, direction:"outgoing"|"incoming", duration (s, 0 if never connected), end_reason (PhoneCallDiscardReason* class name lowercased without prefix: missed/busy/hangup/disconnect/...; null if none), video:bool}`. Empty -> "No calls found matching the criteria."
- notes: only MessageActionPhoneCall kept; date bounds re-enforced client-side; allowlist/blocklist per peer. Stops on messages.Messages, short page, or non-moving offset. Errors: "limit must be between 1 and 500", "Invalid from_date format. Use YYYY-MM-DD.", "from_date must be on or before to_date". flood: history

### create_poll
- class: destructive
- params: `chat_id:int|str` — chat; `question:str` — <=300 chars, non-empty; `options:List[str]|List[Dict]|str` — 2..10 unique options <=100 chars each; `multiple_choice:bool=False`; `quiz_mode:bool=False`; `public_votes:bool=True`; `close_date:Optional[str]=None` — ISO datetime ("Z" accepted); `topic_id:Optional[int]=None` — forum topic; `silent:bool=False`
- telegram API: `messages.SendMediaRequest(peer, media=InputMediaPoll(poll=Poll(id=rand, question=TextWithEntities, answers=[PollAnswer(text, option=bytes([i]))], hash=0, multiple_choice, quiz, public_voters, close_date)), message="", random_id, reply_to=InputReplyToMessage(topic_id) if topic_id, silent)` (`MessagesSendMedia`)
- returns: plain text `Poll created successfully in chat {chat_id}.\nMessageIDs: [id|null]`
- notes: options coercion: str starting "[" parsed as JSON list, else split on newline (if any) or comma; dict options take first of keys option/text/value/title/label, else first non-empty value. Errors: "Error: Poll question cannot be empty.", "...cannot exceed 300 characters.", "Error: Poll options cannot be empty.", "Error: Each poll option cannot exceed 100 characters.", "...at least 2 options.", "...at most 10 options.", "Error: Poll options must be unique.", "Invalid close_date format. Use YYYY-MM-DD HH:MM:SS format." Quiz mode sets quiz=true but no correct_answers are sent (InputMediaPoll.correct_answers omitted) - Telegram likely rejects quiz without it. Extra allowlist check -> PRIVACY error. flood: send

### vote_poll
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:StrictInt` — poll message; `option_indices:List[StrictInt]` — zero-based answer indices, non-empty, unique
- telegram API: `client.get_messages(entity, ids=message_id)` to read MessageMediaPoll; `messages.SendVoteRequest(peer, msg_id, options=[answers[i].option])` (`MessagesSendVote`)
- returns: plain text `Vote submitted for poll {id} in chat {chat_id}.`
- notes: errors: "Error: message_id must be a positive integer.", "Error: option_indices must be a non-empty list of integers.", "...must not contain duplicates.", "Error: Message not found or does not contain a poll.", "Error: Poll is closed.", "Error: This poll only allows one answer.", "Error: Answer index out of range (indices are zero-based)." Extra allowlist check raises ChatAccessDeniedError. flood: send

### send_reaction
- class: write
- params: `chat_id:int|str` — chat; `message_id:int` — target; `emoji:str` — standard emoji or `custom:<document_id>`; `big:bool=False` — big animation
- telegram API: `messages.SendReactionRequest(peer, msg_id, big, reaction=[ReactionEmoji(emoticon) | ReactionCustomEmoji(document_id)])` (`MessagesSendReaction`)
- returns: plain text `Reaction '{emoji}' sent to message {id} in chat {chat_id}.`
- notes: replaces existing reactions (single-item list). Bad custom id -> "Invalid custom reaction. Use custom:<positive document ID>." Uses resolve_input_entity. flood: send

### remove_reaction
- class: destructive
- params: `chat_id:int|str` — chat; `message_id:int` — target
- telegram API: `messages.SendReactionRequest(peer, msg_id, reaction=[])` (empty list removes)
- returns: plain text `Reaction removed from message {id} in chat {chat_id}.`
- notes: flood: send

### get_message_reactions
- class: read
- params: `chat_id:int|str` — chat; `message_id:int` — message; `limit:int=50` — max reactor entries
- telegram API: `client.get_messages(peer, ids=message_id)`; if message has reactions.results -> `messages.GetMessageReactionsListRequest(peer, id, limit)` (`MessagesGetMessageReactionsList`)
- returns: JSON string (json.dumps indent=2, not format_tool_result) `{message_id, chat_id (string of input), reactions:[{user_id (null for non-user peers), emoji ("😀" or "custom:<doc_id>", null for other types), date ISO}], count}`; message missing -> plain text "Message {id} not found in chat {chat_id}."; no reactions -> same JSON with reactions [] count 0
- notes: single page only (no offset pagination); fails for channels/hidden reactor lists (server error). flood: history

### save_draft
- class: write
- params: `chat_id:int|str` — chat; `message:str` — draft text; `reply_to_msg_id:Optional[int]=None` — reply target (in forums, draft goes into that message's topic); `no_webpage:bool=False` — disable link preview; `parse_mode:Optional[str]=None` — 'html' | 'md'/'markdown' | 'plain'/None (rich modes NOT supported); `topic_id:int|str|None=None` — forum topic (1 = General)
- telegram API: `messages.SaveDraftRequest(peer, message, no_webpage, reply_to=InputReplyToMessage(reply_to_msg_id=reply_to_msg_id or topic, top_msg_id=topic), entities)` (`MessagesSaveDraft`); `_draft_reply_topic`: for InputPeerChannel only, `client.get_messages(peer, ids=reply_to_msg_id)` + `message_topic_id` to infer topic (General=1 treated as no topic)
- returns: plain text `Draft saved to chat {chat_id}. Open the chat in Telegram to see and send it.`
- notes: parsing is client-side (Telethon html/markdown parsers -> entities). Unsupported -> "parse_mode='X' is not supported for drafts. Use 'html', 'md' or 'plain'." topic <=0 -> "Error: topic_id must be a positive integer." Not topic-aware decorator. flood: send

### get_drafts
- class: read
- params: (none besides account)
- telegram API: `messages.GetAllDraftsRequest()` (`MessagesGetAllDrafts`) -> Updates with UpdateDraftMessage {peer, top_msg_id, draft}
- returns: JSON string (json.dumps indent=2) `{drafts:[{peer_id (marked: user id / -chat_id / -100..channel_id), message (sanitized), custom_emojis?, links?, date ISO|null, no_webpage, reply_to_msg_id|null, message_html? (Telethon html.unparse of entities, sanitized, max 16384; only if entities)}], count}`; none -> "No drafts found."
- notes: when allowlist/blocklist enabled, drafts filtered per peer (entities from result users/chats, resolve_entity fallback if blocklist has usernames) and by topic allowlist (draft topic = update.top_msg_id or General=1). No validate_id/flood decorator.

### clear_draft
- class: destructive
- params: `chat_id:int|str` — chat
- telegram API: `messages.SaveDraftRequest(peer, message="")`
- returns: plain text `Draft cleared from chat {chat_id}.`
- notes: clears only the non-topic draft (no reply_to/top_msg_id), so forum-topic drafts are untouched. flood: send

### export_unread_messages
- class: write
- params: `chat_ids:List[int|str]` — chats; `output_path:str` — JSON file under allowed roots (default filename unread_messages.json); `resume:bool=True` — skip chats already in existing file; `include_media_metadata:bool=True` — add `media` label (get_media_label) to records
- telegram API: `resolve_entity` per chat; `client.get_dialogs(limit=500)` per chat to find unread_count (messages.getDialogs); `client.get_messages(entity, limit=min(100, unread-collected), add_offset=collected)` (messages.getHistory) newest first
- returns: JSON string `{status:"ok", output_path (absolute), chats_processed, chats_skipped, messages_exported}`. File: `{"chats": {"<marked_id>": {chat_id, unread_count_at_export, messages_exported, messages:[standard message record (+media)]}, "<raw_id>": {"error": "..."}}, ...prior keys}`
- notes: uses MCP roots (ctx) via _resolve_writable_file_path [local-file]. with_account(readonly=True), never marks read. Per-chat allowlist/blocklist and topic-limit refusals written as `{"error": ...}` entries (not validate_id). Unread count 0 -> empty messages list. Unread count assumes the newest N messages are the unread ones (includes outgoing). get_dialogs(limit=500) per chat is O(chats) and misses chats beyond 500 dialogs (count 0). Bug: except block calls log_and_format_error("export_unread_messages", "export_chat_history", e, ...) so the error object lands in `prefix` - error formatting is broken. flood: history

### export_chat_history
- class: write
- params: `chat_id:int|str|List[int|str]` — one or many chats; `output_path:str` — JSON file under allowed roots (default chat_history.json); `resume:bool=True`; `include_media_metadata:bool=True`; `limit:Optional[int]=None` — max messages per chat (None = full history); `offset_date:Optional[str]=None` — ISO datetime or YYYY-MM-DD; only messages before it
- telegram API: `client.get_messages(entity, limit<=100, offset_id=last id, offset_date (first page only))` (messages.getHistory) paging newest -> oldest
- returns: JSON string `{status:"ok", output_path, chats_processed, chats_skipped, messages_exported}`. File: `{"chats": {"<marked_id>": {chat_id, chat_title (title|username|"first last"|id), messages_exported, messages:[standard message record (+media)]}, "<raw_id>": {"error": ...}}}`
- notes: uses MCP roots (ctx) [local-file]. Same allowlist/topic-limit handling and resume logic as export_unread_messages (resume key = marked id). Errors: "Error: offset_date must be in ISO format (YYYY-MM-DD or YYYY-MM-DDTHH:MM:SS), got 'X'.", "Error: limit must be a positive integer." No flood_category decorator. Whole file rewritten at end (no incremental writes; a crash mid-run loses that run).

## profile

### get_me
- class: read
- params: (none)
- telegram API: `client.get_me()` (`users.getUsers([inputUserSelf])`)
- returns: JSON string (indent 2) from format_entity: `{id (marked), name (first+last, sanitized), type:"user", username?, phone?}`
- notes: errors via log_and_format_error.

### update_profile
- class: destructive
- params: `first_name:str=None` — new first name; `last_name:str=None`; `about:str=None` — bio (note `account` is the first positional param in source)
- telegram API: `account.UpdateProfileRequest(first_name, last_name, about)` (`account.updateProfile`; None fields left unchanged as flags unset)
- returns: plain text `Profile updated.`
- notes: no validation; no flood category.

### set_profile_photo
- class: destructive
- params: `file_path:str` — local image path
- telegram API: `client.upload_file` then `photos.UploadProfilePhotoRequest(file=...)` (`photos.uploadProfilePhoto`)
- returns: plain text `Profile photo updated from <safe_path>.`; path error string returned as-is
- notes: uses MCP roots; _resolve_readable_file_path(tool_name="set_profile_photo"). [local-file]

### delete_profile_photo
- class: destructive
- params: `photo_id:int|str=None` — avatar id from list_photos("me") (pass as string; ids exceed 2^53); omit = current photo
- telegram API: `photos.GetUserPhotosRequest(user_id="me", offset, max_id=0, limit)` (`photos.getUserPhotos`), `photos.DeletePhotosRequest(id=[photo])` (`photos.deletePhotos`)
- returns: plain text `Profile photo deleted.` / `Profile photo <id> deleted.` / `No profile photo to delete.` / `No profile photo with id <id>.`
- notes: photo_id parsed as int after stripping whitespace and quotes; bad -> `Invalid photo_id '<x>': expected the numeric id from list_photos.` Omitted: limit=1, deletes photos[0]. With id: pages of 100 via offset until match or a short page.

### get_privacy_settings
- class: read
- params: (none)
- telegram API: `account.GetPrivacyRequest(key=InputPrivacyKeyStatusTimestamp())` (`account.getPrivacy`)
- returns: plain text `str(settings)` — Telethon repr of `account.PrivacyRules` (rules + users + chats); Go port should define its own rendering
- notes: only the "last seen" key is read. TypeError "TLObject was expected" -> version-compat error string.

### set_privacy_settings
- class: destructive
- params: `key:str` — 'status' | 'phone' | 'profile_photo'; `allow_users:List[int|str]=None` — users to add as allow exceptions; `disallow_users:List[int|str]=None` — users to add as disallow exceptions
- telegram API: `account.GetPrivacyRequest(key)` then `account.SetPrivacyRequest(key, rules)` (`account.getPrivacy` / `account.setPrivacy`)
- returns: plain text `Privacy settings for <key> updated successfully.`
- notes: key mapping: status -> InputPrivacyKeyStatusTimestamp, phone -> InputPrivacyKeyPhoneNumber, profile_photo -> InputPrivacyKeyProfilePhoto; other -> `Error: Unsupported privacy key 'x'. Supported keys: status, phone, profile_photo`. Both lists empty -> `Error: Pass allow_users and/or disallow_users. This tool only adds exceptions; the main choice is changed in the Telegram app.` All users resolved first; any unresolvable or non-User -> `Error: Could not find a requested user; privacy settings were not changed.`; self -> refusal `Error: Your own account cannot be a privacy exception. Privacy settings were not changed.` MERGE (never replaces main choice): current PrivacyValueAllowUsers/DisallowUsers users collected into allowed/disallowed maps (user ids resolved via current.users; unknown id -> refusal "Privacy rule names a user Telegram did not return."); every other rule converted PrivacyValueX -> InputPrivacyValueX (chats copied for *Chat* rules; no Input twin -> refusal "Unsupported privacy rule; refusing to drop it."); allow users added (removed from disallowed), then disallow users added (removed from allowed) so a user in both ends disallowed; final order: [InputPrivacyValueAllowUsers?, InputPrivacyValueDisallowUsers?] + other rules (main choice last). Refusals use user_message `Error: <msg> Privacy settings were not changed.` flood: admin_action.

### get_full_user
- class: read
- params: `username:int|str` — username (no @) or user id
- telegram API: `users.GetFullUserRequest(id=entity)` (`users.getFullUser`); `client.get_entity(personal_channel_id)` for the personal channel
- returns: JSON string (compact) `{id, first_name, last_name, username, phone, bio, personal_channel, birthday, bot, verified, premium, common_chats_count, additional_usernames[], language, current_avatar_id, trust{scam?,fake?,restricted?,deleted?,support?,restriction_reasons?[]}, relationship{contact?,mutual_contact?,close_friend?,is_self?}, business{location?,timezone?,intro_title?,intro_description?}, private_forward_name, pinned_message_id, gifts_count}`
- notes: names sanitized; bio sanitized max 1024; personal_channel = `https://t.me/<username>` or the raw id string (also on lookup failure); birthday `YYYY-MM-DD` or `--MM-DD` when year hidden, else null; additional_usernames = `user.usernames` minus primary; current_avatar_id = user.photo.photo_id; trust/relationship include only flags that are true; restriction reason text max 256; business location/intro_title max 256, intro_description max 512, timezone = business_work_hours.timezone_id; gifts_count from full_user.stargifts_count. No validate_id.

### get_bot_info
- class: read
- params: `bot_username:str` — bot username
- telegram API: `users.GetFullUserRequest(id=entity)`
- returns: JSON string (indent 2) `{"bot_info": {id (marked), username, first_name, last_name, is_bot, verified, about?}}`
- notes: about sanitized max 1024; names sanitized. Falsy entity -> `Bot with username X not found.` Does not verify the entity is actually a bot.

### set_bot_commands
- class: destructive
- params: `bot_username:str` — bot username; `commands:list` — list of `{"command","description"}` dicts
- telegram API: `client.get_me()`; `bots.SetBotCommandsRequest(scope=BotCommandScopeDefault(), lang_code="en", commands=[BotCommand...])` (`bots.setBotCommands`)
- returns: plain text `Bot commands set for <bot_username>.`
- notes: current account must be a bot, else `Error: This function can only be used by bot accounts. Your current Telegram account is a regular user account, not a bot.` bot_username is resolved but NOT used in the request (always sets the logged-in bot's own commands, default scope, lang "en"). Missing dict keys -> KeyError via log_and_format_error. flood: admin_action.

### get_user_photos
- class: read
- params: `user_id:int|str` — user; `limit:int=10` — max photos
- telegram API: `photos.GetUserPhotosRequest(user_id=user, offset=0, max_id=0, limit)` (`photos.getUserPhotos`)
- returns: JSON string (indent 2) list of photo ids (ints)
- notes: no limit validation. JSON numbers may exceed 2^53.

### get_user_status
- class: read
- params: `user_id:int|str` — user
- telegram API: resolve_entity only (cached `User.status`; no explicit RPC)
- returns: plain text `str(user.status)` — Telethon repr, e.g. `UserStatusOnline(expires=...)`, `UserStatusRecently(...)`, or `None`
- notes: Go port should render UserStatus variants itself.

## stats

### get_channel_stats
- class: read
- params: `chat_id:int|str` — channel or supergroup; `graphs:list[str]=None` — graph names (without "_graph"); None = defaults growth, followers, members, mute, interactions, messages (those present); [] = none
- telegram API: `channels.GetFullChannelRequest` (channels.getFullChannel: can_view_stats, stats_dc); broadcast -> `stats.GetBroadcastStatsRequest(channel)` (stats.getBroadcastStats); megagroup -> `stats.GetMegagroupStatsRequest(channel)` (stats.getMegagroupStats); async graphs -> `stats.LoadAsyncGraphRequest(token)` (stats.loadAsyncGraph)
- returns: JSON (compact) {chat_id (marked), type "channel"|"supergroup", period {min_date, max_date ISO}, values {<field>: {current, previous}} for every StatsAbsValueAndPrev field, enabled_notifications {part,total,percent(2dp)} (channels), graphs {name: {type, x, series:[{name, values}], percentage?/stacked?/y_scaled?} or {error}}, available_graphs [names], recent_posts [{message_id, views, forwards, reactions}] + recent_stories [{story_id,...}] (channels) | top_posters [{user_id,name,messages,avg_chars}], top_admins [{user_id,name,deleted,kicked,banned}], top_inviters [{user_id,name,invitations}] (supergroups)}
- notes: Raw-request transport (_StatsConnection, conn.send): if full.stats_dc set and != session home DC, borrow an exported sender to that DC for the whole call (Telethon _borrow_exported_sender = auth.exportAuthorization/importAuthorization) and send requests directly on it (no auto flood-sleep/retry); on the home DC a STATS_MIGRATE_X error switches to a borrowed sender for DC X; sender returned on exit (KeyError ignored). In gotd: use client.DC(ctx, dc, ...)/pool invoker for stats_dc. Graph decoding: StatsGraph.json.data JSON with "columns" (each list [key, values...]), "types" (key -> chart type; "x" marks time axis), "names" (key -> display name, sanitized); x values all >= 1e11 converted from Unix ms to UTC ISO, else kept; graph type = first non-x column's type; doubles -> int when whole, NaN/inf -> null; StatsGraphError -> {error (sanitized, 200 chars)}; per-graph failures become {error} (FloodWait re-raised). Errors: not a channel/megagroup -> "Error: statistics are only available for channels and supergroups."; unknown graph names (checked against BroadcastStats/MegagroupStats constructor fields) -> "Error: no graph(s) <x> for channels|supergroups. Available: ..."; !can_view_stats or CHAT_ADMIN_REQUIRED -> "Error: this account cannot view statistics for <chat_id>. Statistics need an admin with access to them, and Telegram offers them only for large enough channels and supergroups."; explicit allow/blocklist re-check -> PRIVACY-prefixed error; other errors CHAT-prefixed via log_and_format_error.

### get_message_stats
- class: read
- params: `chat_id:int|str` — channel; `message_id:int` — post id
- telegram API: `channels.GetFullChannelRequest`; `stats.GetMessageStatsRequest(channel, msg_id)` (stats.getMessageStats); `stats.LoadAsyncGraphRequest` for async graphs; same stats-DC connection as get_channel_stats
- returns: JSON (compact) {chat_id (marked), message_id, graphs: {views: {type,x,series}|{error}, reactions_by_emotion: {type,x,series}|{error}}}
- notes: message_id must be a non-bool int in 1..2^31-1 else "Error: message_id must be a positive integer."; only broadcast channels -> "Error: message statistics are only available for channel posts."; access errors and graph decoding exactly as get_channel_stats.

