package bots

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

// Bot commands can only be set by the bot itself (bots.setBotCommands needs a
// bot login), so this goes through the Bot API with the bot's token.

const (
	maxBotCommands   = 100
	maxBotCommandLen = 32
	maxBotDescLen    = 256
)

var (
	botCommandRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	langCodeRe   = regexp.MustCompile(`^[a-z]{2}$`)
)

type BotCommandArg struct {
	Command     string `json:"command" jsonschema:"required,description=Command without the slash: 1-32 characters a-z\\, 0-9 or _"`
	Description string `json:"description" jsonschema:"required,description=What the command does (1-256 characters)"`
}

// nolint:lll
type SetBotCommandsArguments struct {
	Bot          string          `json:"bot,omitempty" jsonschema:"description=Bot @username. Empty: this account's own bot (bot login) or the only bot in TG_BOT_TOKENS"`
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

func validLanguage(code string) error {
	if code != "" && !langCodeRe.MatchString(code) {
		return errors.New("language_code must be two lower-case letters, such as en or uk")
	}
	return nil
}

func (a SetBotCommandsArguments) validate() error {
	switch a.Scope {
	case "", "default", "all_private_chats", "all_group_chats", "all_chat_administrators":
	default:
		return fmt.Errorf("unknown scope %q", a.Scope)
	}
	if err := validLanguage(a.LanguageCode); err != nil {
		return err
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
	if err := args.validate(); err != nil {
		return nil, err
	}
	scope := args.Scope
	if scope == "" {
		scope = "default"
	}

	b, err := c.botFor(args.Bot)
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
	if _, err := c.callTimeout(b, method, params); err != nil {
		return nil, err
	}
	return kernel.JSONResponse(SetBotCommandsResponse{
		Done:     true,
		Bot:      b.handle(),
		Commands: len(args.Commands),
		Scope:    scope,
		Language: args.LanguageCode,
	})
}
