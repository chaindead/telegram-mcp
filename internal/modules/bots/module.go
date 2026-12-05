// Package bots is the bots module: posting and managing chats as a bot you
// own, and changing the bot itself, through the Bot API.
package bots

import (
	"sync"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the bots module of one account.
type Module struct {
	*kernel.Client

	bots *botAPI

	// chatIDs remembers the ids of chats named by @username.
	mu      sync.Mutex
	chatIDs map[string]int64
}

// New returns the bots module on top of the shared kernel.
func New(c *kernel.Client) *Module {
	return &Module{Client: c, bots: newBotAPI(), chatIDs: map[string]int64{}}
}
