// Package admin is the administration module: creating, configuring and
// deleting groups and channels you own, their members, invite links, join
// requests and statistics.
package admin

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the administration module of one account.
type Module struct {
	*kernel.Client
}

// New returns the administration module on top of the shared kernel.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
