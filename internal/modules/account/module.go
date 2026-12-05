// Package account is the account module: who you are (profile, privacy,
// photo), the accounts this server runs, and logging in (auth).
package account

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Module is the account module of one account.
type Module struct {
	*kernel.Client
}

// New returns the account module on top of the shared kernel.
func New(c *kernel.Client) *Module { return &Module{Client: c} }
