# Architecture

The server is split into modules along the lines of domain-driven design. Each module owns one part of Telegram (chats, messages, contacts...) with its tools and its state. Modules never import each other; they talk over an event bus. What every module needs (the connection, name resolution, limits) lives in a shared kernel.

```
main (serve, auth, accounts)
  └── internal/app                composition root: builds each account, merges tools
        ├── internal/modules/*    one package per module, each embeds *kernel.Client
        │     └── may import: kernel, contracts, platform/eventbus
        ├── internal/kernel       shared kernel: connection, peers, resolve, policies, tool wrapper
        │     └── may import: contracts, platform/eventbus
        ├── internal/contracts    events and queries modules exchange (imports nothing of ours)
        └── internal/platform/eventbus   the bus (imports nothing of ours)
```

`internal/app/layout_test.go` fails the build when an import breaks these rules.

## Modules

| Module | Package | Owns | Tools |
|---|---|---|---|
| Account | `modules/account` | your profile, privacy, photo; the accounts list; login (QR, phone, 2FA, bot token) | 11 |
| Chats | `modules/chats` | listing and reading chats, folders, forum topics, mute/archive, joining | 34 |
| Admin | `modules/admin` | creating and configuring groups and channels, members, invite links, join requests, statistics | 40 |
| Messaging | `modules/messaging` | reading, searching, sending, editing, deleting and exporting messages | 36 |
| Contacts | `modules/contacts` | address book, blocking, phone lookups, local aliases | 17 |
| Media | `modules/media` | inspecting, downloading and sending photos, videos, files, stickers, emoji | 21 |
| Bots | `modules/bots` | posting and managing chats as a bot you own, and the bot's profile, through the Bot API | 20 |
| Realtime | `modules/realtime` | updates while the server runs, event waits, message bursts, the feed file | 7 |
| Audit | `modules/audit` | the audit log of write and destructive calls | none |

Each module has the same shape:

- `module.go`: the `Module` type (embeds `*kernel.Client`, holds the module's own state) and `New`.
- `tools.go`: `Tools()`, the module's tools with their tiers.
- the handlers, one file per area.

## Shared kernel

`internal/kernel` is what more than one module needs and what has no single owner:

- the Telegram connection (`Client.Do`), session storage and the SQLite store;
- the peer cache, name resolution (`ResolvePeer`) and `ChatRef`;
- chat allow/block lists, topic scopes and the send policy with its hourly limit;
- the tool wrapper: `Tool`, tiers, the confirm gate, `TG_EXPOSED_TOOLS` filtering;
- argument and response types used by several modules, and helpers for history, uploads and formatting.

Code moves into the kernel only when a second module needs it. Code used by one module stays in that module.

## Event bus

`internal/platform/eventbus` has two kinds of message:

- **Events**: a module publishes a fact, any number of modules subscribe. `eventbus.Publish` / `eventbus.Subscribe`.
- **Queries**: a module asks, exactly one module answers. `eventbus.Ask` / `eventbus.Handle`. `Ask` returns `ErrNoHandler` when no module answers.

Delivery is synchronous, in subscription order, so a tool call sees the effect of its events before it returns. A subscriber that panics is logged and skipped. Every account has its own bus (`kernel.Client.Bus`), so events never cross accounts.

The messages are in `internal/contracts`:

| Message | Kind | From | To |
|---|---|---|---|
| `ToolInvoked` | event | kernel tool wrapper, after each write or destructive call | audit |
| `ResolveAlias` → `AliasTarget` | query | kernel, while resolving a chat name | contacts |

## Accounts

`app.NewAccount` builds one account: its kernel client, its bus and all modules wired to that bus. With several accounts, `app.MultiAccountTools` merges their tools into one set with an `account` argument (see the README).

## Bot accounts

An account logged in with `auth --bot` has a row in `bot_logins` (account, bot id, username, token) next to its session; `kernel.Client.Bot` is set when it loads. The kernel then lets the resolver address users and channels by bare id (access hash 0, which Telegram allows bots), and `GuardedAction` checks that the bot may post in the chat instead of looking for a dialog. `app.Account.Tools` keeps only the tools in `app/bottools.go` plus every `tg_bot_*` tool; `app/bottools_test.go` fails when a listed tool no longer exists.

The `tg_bot_*` tools call the Bot API over HTTPS with the account's own bot token or one from `TG_BOT_TOKENS`. They share the send policy through `kernel.GuardedBotAction` and the access lists through `kernel.BotChatAccess`, using the chat id the Bot API reports.

## Adding things

- **A tool**: add the handler to its module and a `kernel.NewTool(c.Client, ...)` line to the module's `tools.go`.
- **A module**: create `internal/modules/<name>` with `module.go` and `tools.go`, build it in `app.NewAccount` and add it to `Account.Tools`.
- **Talking to another module**: add an event or query to `internal/contracts`, publish or ask it, and subscribe or handle it in the other module. Do not import the other module.
