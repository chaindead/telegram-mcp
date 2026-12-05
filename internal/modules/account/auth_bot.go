package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

// AuthBot logs an account in with a bot token from @BotFather. The account
// then runs as the bot: the tools a bot may use work as before, and the Bot
// API tools use this token. The token is never logged.
func AuthBot(token string, appID int64, appHash string, sessionPath, account string, newSession bool) error {
	if err := kernel.ValidAccountLabel(account); err != nil {
		return err
	}
	if !kernel.IsSQLitePath(sessionPath) {
		return fmt.Errorf("bot accounts need a SQLite session database: set TG_SESSION_PATH to a .db file (now %s)", filepath.Base(sessionPath))
	}
	token = strings.TrimSpace(token)
	botID, err := kernel.BotTokenID(token)
	if err != nil {
		return err
	}
	if newSession {
		if err := kernel.ResetSession(sessionPath, account); err != nil {
			return fmt.Errorf("reset session: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0700); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	storage, err := kernel.NewSessionStorage(sessionPath, account)
	if err != nil {
		return fmt.Errorf("session storage: %w", err)
	}
	session, ok := storage.(*kernel.SQLiteSession)
	if !ok {
		return errors.New("bot accounts need a SQLite session database")
	}
	defer session.Close()

	opts := telegram.Options{SessionStorage: storage, Device: kernel.DeviceConfig()}
	if newOpts, err := telegram.OptionsFromEnvironment(opts); err == nil {
		opts = newOpts
	}
	client := telegram.NewClient(int(appID), appHash, opts)

	return client.Run(context.Background(), func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		if !status.Authorized {
			if _, err := client.Auth().Bot(ctx, token); err != nil {
				return fmt.Errorf("bot login: %s", strings.ReplaceAll(err.Error(), token, "<token>"))
			}
		}

		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self info: %w", err)
		}
		if !self.Bot || self.ID != botID {
			return fmt.Errorf("account %q is already logged in as someone else (id %d): add --new to replace that login", account, self.ID)
		}

		if err := kernel.SaveBotLogin(session.DB, account, kernel.BotLogin{ID: self.ID, Username: self.Username, Token: token}); err != nil {
			return err
		}
		log.Info().Str("account", account).Str("username", self.Username).Int64("id", self.ID).Msg("Logged in as bot")
		return nil
	})
}

// ReadBotToken asks for the bot token with hidden input, so it does not end
// up in the shell history.
func ReadBotToken() (string, error) {
	fmt.Print("🤖 Bot token from @BotFather (hidden): ")
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("read token: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// RefuseUserLoginOverBot stops a phone or QR login from reusing the session
// of a bot account, which would mix the two.
func RefuseUserLoginOverBot(sessionPath, account string, newSession bool) error {
	if newSession || !kernel.IsSQLitePath(sessionPath) {
		return nil
	}
	if _, err := os.Stat(sessionPath); err != nil {
		return nil
	}
	db, err := kernel.OpenSQLiteDB(sessionPath)
	if err != nil {
		return err
	}
	defer db.Close()
	bot, err := kernel.LoadBotLogin(db, account)
	if err != nil {
		return err
	}
	if bot != nil {
		return fmt.Errorf("account %q is the bot @%s: add --new to replace it with a user login, or pick another --account", account, bot.Username)
	}
	return nil
}
