// Bot accounts: an account logged in with a bot token instead of a phone.

package kernel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gotd/td/tg"
)

// BotLogin is an account that logged in with a bot token (auth --bot). The
// token is kept next to the session (the same database, mode 0600), so the
// Bot API tools of this account work without TG_BOT_TOKENS.
type BotLogin struct {
	ID       int64
	Username string
	Token    string
}

var botTokenRe = regexp.MustCompile(`^([0-9]{5,20}):[A-Za-z0-9_-]{30,}$`)

// BotTokenID checks the shape of a bot token from @BotFather and returns the
// bot's user id (the part before the colon). The token is not in the error.
func BotTokenID(token string) (int64, error) {
	m := botTokenRe.FindStringSubmatch(strings.TrimSpace(token))
	if m == nil {
		return 0, errors.New("this does not look like a bot token from @BotFather (123456789:AA...)")
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, errors.New("bot token: bad bot id")
	}
	return id, nil
}

// SaveBotLogin records that an account is a bot.
func SaveBotLogin(db *sql.DB, account string, b BotLogin) error {
	if err := EnsureAccountTables(db); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT INTO bot_logins (account, bot_id, username, token, added_at) VALUES (?, ?, ?, ?, unixepoch())
		ON CONFLICT(account) DO UPDATE SET bot_id = excluded.bot_id, username = excluded.username, token = excluded.token, added_at = excluded.added_at`,
		account, b.ID, b.Username, strings.TrimSpace(b.Token))
	if err != nil {
		return fmt.Errorf("save bot login: %w", err)
	}
	return nil
}

// LoadBotLogin returns the bot login of an account, or nil for a user account.
func LoadBotLogin(db *sql.DB, account string) (*BotLogin, error) {
	if db == nil {
		return nil, nil
	}
	var b BotLogin
	err := db.QueryRow(`SELECT bot_id, username, token FROM bot_logins WHERE account = ?`, account).Scan(&b.ID, &b.Username, &b.Token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load bot login: %w", err)
	}
	return &b, nil
}

// BotLogins maps account labels to bot usernames, for the accounts list.
func BotLogins(db *sql.DB) (map[string]string, error) {
	rows, err := db.Query(`SELECT account, username FROM bot_logins`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var account, username string
		if err := rows.Scan(&account, &username); err != nil {
			return nil, err
		}
		out[account] = username
	}
	return out, rows.Err()
}

// IsBot reports whether this account logged in as a bot.
func (c *Client) IsBot() bool { return c != nil && c.Bot != nil }

// botCanSend is the recipient check for bot accounts. A bot has no dialog
// list, so instead of "the dialog exists" it checks that the bot is in the
// group or may post in the channel. Users are left to Telegram: a bot can
// only write to people who started it.
func (c *Client) botCanSend(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) error {
	kind, id := InputPeerKindID(peer)
	switch p := peer.(type) {
	case *tg.InputPeerUser:
		return nil
	case *tg.InputPeerChannel:
		res, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}})
		if err != nil {
			return fmt.Errorf("check channel: %w", err)
		}
		chats := res.GetChats()
		c.Peers.Add(nil, chats)
		return CanSendTo(kind, id, true, nil, chats)
	case *tg.InputPeerChat:
		res, err := api.MessagesGetChats(ctx, []int64{p.ChatID})
		if err != nil {
			return fmt.Errorf("check group: %w", err)
		}
		chats := res.GetChats()
		c.Peers.Add(nil, chats)
		return CanSendTo(kind, id, true, nil, chats)
	}
	return errors.New("refused: unsupported chat")
}
