// Package chats is the chats module: listing and reading chats, folders,
// forum topics, your own chat settings (mute, archive) and joining chats.
package chats

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the chats module of one account.
type Module struct {
	*kernel.Client

	joins *kernel.LookupCap
}

// New returns the chats module on top of the shared kernel.
func New(c *kernel.Client) *Module {
	return &Module{Client: c, joins: kernel.NewLookupCap("channel join", joinsPerHour, 2)}
}
