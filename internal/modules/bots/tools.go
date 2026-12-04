package bots

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the bots module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_set_bot_commands", "Replace the command list of a bot you own, through the Bot API. Needs the bot's token in TG_BOT_TOKENS. Users of the bot see the new list", kernel.TierDestructive, c.SetBotCommands),
	)
	return tools
}
