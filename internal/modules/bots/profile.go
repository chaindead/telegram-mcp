package bots

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"unicode/utf8"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

// ---- tg_bot_get_info ----

// nolint:lll
type BotInfoArguments struct {
	Bot          string `json:"bot,omitempty" jsonschema:"description=Bot @username. Empty: every bot this account can act as"`
	LanguageCode string `json:"language_code,omitempty" jsonschema:"description=Two-letter language code for the name\\, descriptions and commands (empty: the default ones)"`
}

type BotInfo struct {
	Bot              string          `json:"bot"`
	ID               int64           `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	ShortDescription string          `json:"short_description"`
	Commands         json.RawMessage `json:"commands,omitempty"`
	CanJoinGroups    bool            `json:"can_join_groups"`
	ReadsAllMessages bool            `json:"reads_all_group_messages"`
	Inline           bool            `json:"inline_mode"`
	Webhook          string          `json:"webhook,omitempty"`
	PendingUpdates   int             `json:"pending_updates,omitempty"`
	OwnLogin         bool            `json:"own_login,omitempty"`
}

type BotInfoResponse struct {
	Bots []BotInfo `json:"bots"`
}

// GetInfo describes the bots this account can act as.
func (c *Module) GetInfo(args BotInfoArguments) (*mcp.ToolResponse, error) {
	if err := validLanguage(args.LanguageCode); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*botAPITimeout)
	defer cancel()

	var list []bot
	if args.Bot != "" {
		b, err := c.pickBot(ctx, args.Bot)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	} else {
		all, err := c.allBots(ctx)
		if err != nil {
			return nil, err
		}
		list = all
	}

	rsp := BotInfoResponse{Bots: []BotInfo{}}
	for _, b := range list {
		info, err := c.describe(ctx, b, args.LanguageCode)
		if err != nil {
			return nil, err
		}
		rsp.Bots = append(rsp.Bots, info)
	}
	return kernel.JSONResponse(rsp)
}

// allBots is the own bot login plus every bot in TG_BOT_TOKENS.
func (c *Module) allBots(ctx context.Context) ([]bot, error) {
	var out []bot
	if c.Client != nil && c.Client.Bot != nil {
		out = append(out, bot{token: c.Client.Bot.Token, username: c.Client.Bot.Username})
	}
	names, err := c.bots.knownNames(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(out) > 0 && out[0].token == names[k] {
			continue
		}
		out = append(out, bot{token: names[k], username: k})
	}
	if len(out) == 0 {
		return nil, errNoBotToken
	}
	return out, nil
}

func (c *Module) describe(ctx context.Context, b bot, lang string) (BotInfo, error) {
	call := func(method string, params map[string]any) (json.RawMessage, error) {
		if lang != "" && method != "getMe" && method != "getWebhookInfo" {
			params["language_code"] = lang
		}
		return c.bots.call(ctx, b.token, method, params)
	}

	raw, err := call("getMe", map[string]any{})
	if err != nil {
		return BotInfo{}, err
	}
	var me struct {
		ID            int64  `json:"id"`
		Username      string `json:"username"`
		FirstName     string `json:"first_name"`
		CanJoinGroups bool   `json:"can_join_groups"`
		ReadAll       bool   `json:"can_read_all_group_messages"`
		Inline        bool   `json:"supports_inline_queries"`
	}
	_ = json.Unmarshal(raw, &me)
	info := BotInfo{
		Bot: "@" + me.Username, ID: me.ID, Name: me.FirstName,
		CanJoinGroups: me.CanJoinGroups, ReadsAllMessages: me.ReadAll, Inline: me.Inline,
		OwnLogin: c.Client != nil && c.Client.Bot != nil && c.Client.Bot.Token == b.token,
	}

	text := func(method, field string) string {
		raw, err := call(method, map[string]any{})
		if err != nil {
			return ""
		}
		var v map[string]string
		_ = json.Unmarshal(raw, &v)
		return v[field]
	}
	if name := text("getMyName", "name"); name != "" {
		info.Name = name
	}
	info.Description = text("getMyDescription", "description")
	info.ShortDescription = text("getMyShortDescription", "short_description")
	if cmds, err := call("getMyCommands", map[string]any{}); err == nil {
		info.Commands = cmds
	}
	if raw, err := call("getWebhookInfo", map[string]any{}); err == nil {
		var wh struct {
			URL     string `json:"url"`
			Pending int    `json:"pending_update_count"`
		}
		_ = json.Unmarshal(raw, &wh)
		// Only the host: webhook paths often carry a secret.
		if u, err := url.Parse(wh.URL); err == nil && u.Host != "" {
			info.Webhook = u.Scheme + "://" + u.Host + "/…"
		}
		info.PendingUpdates = wh.Pending
	}
	return info, nil
}

// ---- tg_bot_set_profile ----

// nolint:lll
type BotSetProfileArguments struct {
	Bot              string  `json:"bot,omitempty" jsonschema:"description=Bot @username to act as. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
	Name             *string `json:"name,omitempty" jsonschema:"description=Display name (up to 64 characters); empty string resets it for this language"`
	Description      *string `json:"description,omitempty" jsonschema:"description=What people see in an empty chat with the bot (up to 512 characters); empty string clears it"`
	ShortDescription *string `json:"short_description,omitempty" jsonschema:"description=Shown on the bot's profile and in shares (up to 120 characters); empty string clears it"`
	LanguageCode     string  `json:"language_code,omitempty" jsonschema:"description=Two-letter language code: set the texts only for users with this language (empty: the default texts)"`
	kernel.Confirm
}

// SetProfile changes the bot's name and descriptions.
func (c *Module) SetProfile(args BotSetProfileArguments) (*mcp.ToolResponse, error) {
	if args.Name == nil && args.Description == nil && args.ShortDescription == nil {
		return nil, errors.New("nothing to change: give name, description or short_description")
	}
	if err := validLanguage(args.LanguageCode); err != nil {
		return nil, err
	}
	type change struct {
		method, field string
		value         *string
		max           int
	}
	changes := []change{
		{"setMyName", "name", args.Name, 64},
		{"setMyDescription", "description", args.Description, 512},
		{"setMyShortDescription", "short_description", args.ShortDescription, 120},
	}
	for _, ch := range changes {
		if ch.value != nil && utf8.RuneCountInString(*ch.value) > ch.max {
			return nil, errors.New(ch.field + " is too long")
		}
	}
	b, err := c.botFor(args.Bot)
	if err != nil {
		return nil, err
	}
	rsp := BotDoneResponse{Done: true, Bot: b.handle()}
	for _, ch := range changes {
		if ch.value == nil {
			continue
		}
		params := map[string]any{ch.field: *ch.value}
		if args.LanguageCode != "" {
			params["language_code"] = args.LanguageCode
		}
		if _, err := c.callTimeout(b, ch.method, params); err != nil {
			return nil, partial(rsp, err)
		}
		rsp.Changed = append(rsp.Changed, ch.field)
	}
	return kernel.JSONResponse(rsp)
}
