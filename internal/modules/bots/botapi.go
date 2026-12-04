package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

// Bot commands can only be set by the bot itself (bots.setBotCommands needs a
// bot login), so this goes through the Bot API with the bot's token from
// TG_BOT_TOKENS. Tokens are never shown, logged or put in errors.

const (
	botAPIBase       = "https://api.telegram.org"
	botAPITimeout    = 15 * time.Second
	maxBotCommands   = 100
	maxBotCommandLen = 32
	maxBotDescLen    = 256
)

var botCommandRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

type botAPI struct {
	base   string
	http   *http.Client
	tokens []string

	mu    sync.Mutex
	names map[string]string // lower-case username -> token
}

// SetBotTokens sets the Bot API tokens of bots you own (TG_BOT_TOKENS).
func (c *Module) SetBotTokens(tokens []string) {
	var clean []string
	for _, t := range tokens {
		if t = strings.TrimSpace(t); t != "" {
			clean = append(clean, t)
		}
	}
	c.bots = &botAPI{base: botAPIBase, http: &http.Client{Timeout: botAPITimeout}, tokens: clean}
}

type botAPIResult struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

// call runs one Bot API method. Errors name the method, never the URL,
// because the URL holds the token.
func (b *botAPI) call(ctx context.Context, token, method string, params any) (json.RawMessage, error) {
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("bot api %s: bad request", method)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("bot api %s: timed out", method)
		}
		return nil, fmt.Errorf("bot api %s: request failed", method)
	}
	defer resp.Body.Close()

	var res botAPIResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, fmt.Errorf("bot api %s: HTTP %d", method, resp.StatusCode)
	}
	if !res.OK {
		return nil, fmt.Errorf("bot api %s: %s", method, strings.ReplaceAll(res.Description, token, "<token>"))
	}
	return res.Result, nil
}

// tokenFor finds the token of a bot by its username (asks getMe once per token).
func (b *botAPI) tokenFor(ctx context.Context, username string) (string, error) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.names == nil {
		names := map[string]string{}
		for i, token := range b.tokens {
			raw, err := b.call(ctx, token, "getMe", struct{}{})
			if err != nil {
				return "", fmt.Errorf("TG_BOT_TOKENS entry %d: %w", i+1, err)
			}
			var me struct {
				Username string `json:"username"`
			}
			if err := json.Unmarshal(raw, &me); err != nil {
				return "", fmt.Errorf("TG_BOT_TOKENS entry %d: bad getMe answer", i+1)
			}
			names[strings.ToLower(me.Username)] = token
		}
		b.names = names // only after every token answered, so a failure is retried
	}
	token, ok := b.names[want]
	if !ok {
		known := make([]string, 0, len(b.names))
		for name := range b.names {
			known = append(known, "@"+name)
		}
		return "", fmt.Errorf("no token for @%s in TG_BOT_TOKENS (known: %s)", want, strings.Join(known, ", "))
	}
	return token, nil
}

type BotCommandArg struct {
	Command     string `json:"command" jsonschema:"required,description=Command without the slash: 1-32 characters a-z\\, 0-9 or _"`
	Description string `json:"description" jsonschema:"required,description=What the command does (1-256 characters)"`
}

// nolint:lll
type SetBotCommandsArguments struct {
	Bot          string          `json:"bot" jsonschema:"required,description=Bot @username. Its token must be in TG_BOT_TOKENS"`
	Commands     []BotCommandArg `json:"commands" jsonschema:"description=The full new command list (replaces the current one). Empty removes the commands for this scope and language"`
	Scope        string          `json:"scope,omitempty" jsonschema:"enum=default,enum=all_private_chats,enum=all_group_chats,enum=all_chat_administrators,description=Where the list shows (default: everywhere without a more specific list)"`
	LanguageCode string          `json:"language_code,omitempty" jsonschema:"description=Two-letter language code: the list shows only to users with this language. Empty: everyone"`
	kernel.Confirm
}

type SetBotCommandsResponse struct {
	Done     bool   `json:"done"`
	Bot      string `json:"bot"`
	Commands int    `json:"commands"`
	Scope    string `json:"scope"`
	Language string `json:"language_code,omitempty"`
}

func (a SetBotCommandsArguments) validate() error {
	switch a.Scope {
	case "", "default", "all_private_chats", "all_group_chats", "all_chat_administrators":
	default:
		return fmt.Errorf("unknown scope %q", a.Scope)
	}
	if a.LanguageCode != "" && !regexp.MustCompile(`^[a-z]{2}$`).MatchString(a.LanguageCode) {
		return errors.New("language_code must be two lower-case letters, such as en or uk")
	}
	if len(a.Commands) > maxBotCommands {
		return fmt.Errorf("at most %d commands", maxBotCommands)
	}
	seen := map[string]bool{}
	for _, cmd := range a.Commands {
		name := strings.TrimPrefix(cmd.Command, "/")
		if !botCommandRe.MatchString(name) {
			return fmt.Errorf("command %q: use 1-%d characters a-z, 0-9 or _", cmd.Command, maxBotCommandLen)
		}
		if seen[name] {
			return fmt.Errorf("command %q appears twice", name)
		}
		seen[name] = true
		if n := len([]rune(strings.TrimSpace(cmd.Description))); n == 0 || n > maxBotDescLen {
			return fmt.Errorf("command %q: description must be 1-%d characters", name, maxBotDescLen)
		}
	}
	return nil
}

// SetBotCommands replaces the command list of a bot you own.
func (c *Module) SetBotCommands(args SetBotCommandsArguments) (*mcp.ToolResponse, error) {
	if c.bots == nil || len(c.bots.tokens) == 0 {
		return nil, errors.New("set TG_BOT_TOKENS to the token of the bot (from @BotFather) to change its commands")
	}
	if err := args.validate(); err != nil {
		return nil, err
	}
	scope := args.Scope
	if scope == "" {
		scope = "default"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*botAPITimeout)
	defer cancel()
	token, err := c.bots.tokenFor(ctx, args.Bot)
	if err != nil {
		return nil, err
	}

	params := map[string]any{"scope": map[string]string{"type": scope}}
	if args.LanguageCode != "" {
		params["language_code"] = args.LanguageCode
	}
	method := "deleteMyCommands"
	if len(args.Commands) > 0 {
		method = "setMyCommands"
		cmds := make([]map[string]string, len(args.Commands))
		for i, cmd := range args.Commands {
			cmds[i] = map[string]string{"command": strings.TrimPrefix(cmd.Command, "/"), "description": strings.TrimSpace(cmd.Description)}
		}
		params["commands"] = cmds
	}
	if _, err := c.bots.call(ctx, token, method, params); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(SetBotCommandsResponse{
		Done:     true,
		Bot:      "@" + strings.TrimPrefix(strings.TrimSpace(args.Bot), "@"),
		Commands: len(args.Commands),
		Scope:    scope,
		Language: args.LanguageCode,
	})
}
