// Package messaging is the messaging module: reading, searching, sending,
// editing, deleting and exporting messages, drafts, reactions and polls.
package messaging

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the messaging module of one account.
type Module struct {
	*kernel.Client
}

// New returns the messaging module on top of the shared kernel.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
