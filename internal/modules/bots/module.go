// Package bots is the bots module: changing bots you own through the Bot API.
package bots

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the bots module of one account.
type Module struct {
	*kernel.Client

	bots *botAPI
}

// New returns the bots module on top of the shared kernel.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
