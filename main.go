package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

const (
	dir = ".telegram-mcp"
)

func main() {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	debugPath := os.Getenv("TG_DEBUG_LOG")
	if debugPath != "" {
		logFile, err := os.OpenFile(debugPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to open debug log file")
		}

		log.Logger = log.Output(logFile)
		log.Info().Msgf("Enabling debug logging to %s", debugPath)
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to get home dir")
	}

	configDir := filepath.Join(homeDir, dir)
	sesionPath := filepath.Join(configDir, "session.json")

	app := &cli.Command{
		Name:  "telegram-mcp",
		Usage: "Telegram MCP server",
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:    "app-id",
				Usage:   "Telegram App ID (required to serve and to auth)",
				Sources: cli.EnvVars("TG_APP_ID"),
			},
			&cli.StringFlag{
				Name:    "api-hash",
				Usage:   "Telegram API Hash (required to serve and to auth)",
				Sources: cli.EnvVars("TG_API_HASH"),
			},
			&cli.StringFlag{
				Name:    "session",
				Usage:   "Path to session file (.db/.sqlite = SQLite, otherwise JSON)",
				Value:   sesionPath,
				Sources: cli.EnvVars("TG_SESSION_PATH"),
			},
			&cli.StringFlag{
				Name:    "account",
				Usage:   "Account label: which account auth logs in, and the account read tools use when none is named",
				Value:   "default",
				Sources: cli.EnvVars("TG_ACCOUNT"),
			},
			&cli.StringSliceFlag{
				Name:    "accounts",
				Usage:   "Only run these accounts of the session database (comma separated labels). Empty: all",
				Sources: cli.EnvVars("TG_ACCOUNTS"),
			},
			&cli.StringSliceFlag{
				Name:    "bot-tokens",
				Usage:   "Bot API tokens of bots you own, for the tg_bot_* tools (comma separated)",
				Sources: cli.EnvVars("TG_BOT_TOKENS"),
			},
			&cli.StringFlag{
				Name:    "schema-version",
				Usage:   "JSON Schema version URL (e.g. https://json-schema.org/draft-07/schema#)",
				Sources: cli.EnvVars("TG_SCHEMA_VERSION"),
			},
			&cli.BoolFlag{
				Name:    "events",
				Usage:   "Keep the connection open and record new messages for tg_wait_for_events (ids and senders only, in memory)",
				Sources: cli.EnvVars("TG_EVENTS"),
			},
			&cli.IntFlag{
				Name:    "event-log-size",
				Usage:   "How many recent events tg_wait_for_events keeps in memory",
				Value:   2000,
				Sources: cli.EnvVars("TG_EVENT_LOG_SIZE"),
			},
			&cli.StringFlag{
				Name:    "event-feed-file",
				Usage:   "File tg_enable_incoming_feed writes to (default: incoming_feed.jsonl next to the session file)",
				Sources: cli.EnvVars("TG_EVENT_FEED_FILE"),
			},
			&cli.BoolFlag{
				Name:    "event-feed",
				Usage:   "Start the incoming feed with the server (needs --events)",
				Sources: cli.EnvVars("TG_EVENT_FEED"),
			},
			&cli.BoolFlag{
				Name:    "allow-send",
				Usage:   "Enable tg_send_message (real sending). Off by default: only drafts",
				Sources: cli.EnvVars("TG_ALLOW_SEND"),
			},
			&cli.StringSliceFlag{
				Name:    "send-allow",
				Usage:   "Only dialogs messages may be sent to (comma separated names, \"me\" = Saved Messages). Empty: only dialogs that already exist",
				Sources: cli.EnvVars("TG_SEND_ALLOW"),
			},
			&cli.IntFlag{
				Name:    "send-max-per-hour",
				Usage:   "Maximum messages sent per rolling hour",
				Value:   20,
				Sources: cli.EnvVars("TG_SEND_MAX_PER_HOUR"),
			},
			&cli.IntFlag{
				Name:    "phone-lookups-per-day",
				Usage:   "Maximum tg_resolve_phone lookups per rolling 24 hours (0 disables them)",
				Value:   10,
				Sources: cli.EnvVars("TG_PHONE_LOOKUPS_PER_DAY"),
			},
			&cli.StringFlag{
				Name:    "export-dir",
				Usage:   "Folder tg_export writes to (default: exports/ next to the session file)",
				Sources: cli.EnvVars("TG_EXPORT_DIR"),
			},
			&cli.StringFlag{
				Name:    "download-dir",
				Usage:   "Folder tg_download_media writes to (default: downloads/ next to the session file)",
				Sources: cli.EnvVars("TG_DOWNLOAD_DIR"),
			},
			&cli.IntFlag{
				Name:    "download-max-mb",
				Usage:   "Largest file tg_download_media saves, in MB",
				Value:   200,
				Sources: cli.EnvVars("TG_DOWNLOAD_MAX_MB"),
			},
			&cli.StringFlag{
				Name:    "upload-dir",
				Usage:   "The only folder files may be sent from (default: uploads/ next to the session file)",
				Sources: cli.EnvVars("TG_UPLOAD_DIR"),
			},
			&cli.IntFlag{
				Name:    "upload-max-mb",
				Usage:   "Largest file (or album) the send tools upload, in MB",
				Value:   50,
				Sources: cli.EnvVars("TG_UPLOAD_MAX_MB"),
			},
			&cli.StringFlag{
				Name:    "exposed-tools",
				Usage:   "Which tools to offer: default (read+write), read-only or all, then +name,... / -name,...",
				Sources: cli.EnvVars("TG_EXPOSED_TOOLS"),
			},
			&cli.StringSliceFlag{
				Name:    "allowed-chats",
				Usage:   "Write and destructive tools only work in these chats (comma separated names; chat#12 = only topic 12 of a forum)",
				Sources: cli.EnvVars("TG_ALLOWED_CHATS"),
			},
			&cli.StringSliceFlag{
				Name:    "blocked-chats",
				Usage:   "Chats every tool refuses and listings hide (comma separated names)",
				Sources: cli.EnvVars("TG_BLOCKED_CHATS"),
			},
			&cli.BoolFlag{
				Name:        "dry",
				Usage:       "Test configuration",
				Local:       true,
				HideDefault: true,
			},
		},
		Commands: []*cli.Command{
			{
				Name:  "auth",
				Usage: "Authenticate with Telegram",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "phone",
						Usage:   "Phone number to authenticate with (not needed with --qr)",
						Aliases: []string{"p"},
					},
					&cli.BoolFlag{
						Name:        "qr",
						Usage:       "Log in by scanning a QR code in the Telegram app",
						HideDefault: true,
					},
					&cli.BoolFlag{
						Name:        "bot",
						Usage:       "Log in as a bot: asks for its token from @BotFather (hidden). Needs a SQLite session (.db)",
						HideDefault: true,
					},
					&cli.StringFlag{
						Name:        "bot-token",
						Usage:       "Log in as the bot with this token, without asking (prefer --bot or the env var: a flag stays in the shell history)",
						HideDefault: true,
						Sources:     cli.EnvVars("TG_LOGIN_BOT_TOKEN"),
					},
					&cli.StringFlag{
						Name:        "password",
						Usage:       "Password for 2FA if exists",
						HideDefault: true,
					},
					&cli.BoolFlag{
						Name:        "new",
						Usage:       "Remove old session and create new one",
						HideDefault: true,
					},
				},
				Action: authCommand,
			},
			{
				Name:   "accounts",
				Usage:  "List the accounts in the session database",
				Action: accountsList,
				Commands: []*cli.Command{
					{
						Name:      "rename",
						Usage:     "Rename an account: accounts rename <old> <new>",
						ArgsUsage: "<old> <new>",
						Action:    accountsRename,
					},
					{
						Name:      "remove",
						Usage:     "Delete an account's session and data: accounts remove <label> --yes",
						ArgsUsage: "<label>",
						Flags: []cli.Flag{&cli.BoolFlag{
							Name:  "yes",
							Usage: "Confirm the deletion",
						}},
						Action: accountsRemove,
					},
				},
			},
		},
		Action: serve,
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal().Msg(err.Error())
	}
}
