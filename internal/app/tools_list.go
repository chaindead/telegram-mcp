package app

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools returns every tool the account offers, module by module, with its
// tier. A bot account gets only the tools a bot may use. The exposure filter (TG_EXPOSED_TOOLS) decides which of them are
// registered.
func (a *Account) Tools() []kernel.Tool {
	var tools []kernel.Tool
	for _, m := range []interface{ Tools() []kernel.Tool }{
		a.Account, a.Chats, a.Admin, a.Messaging, a.Contacts, a.Media, a.Bots, a.Realtime,
	} {
		tools = append(tools, m.Tools()...)
	}
	if a.Kernel.IsBot() {
		return forBotAccount(tools)
	}
	return tools
}
