// Package app is the composition root: it builds each account from the
// shared kernel and the modules, and turns their tools into one MCP tool set.
//
// Every account gets its own kernel (connection, peer cache, limits) and its
// own event bus; the modules of one account talk only over that bus.
package app

import (
	"database/sql"
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/modules/account"
	"github.com/chaindead/telegram-mcp/internal/modules/admin"
	"github.com/chaindead/telegram-mcp/internal/modules/audit"
	"github.com/chaindead/telegram-mcp/internal/modules/bots"
	"github.com/chaindead/telegram-mcp/internal/modules/chats"
	"github.com/chaindead/telegram-mcp/internal/modules/contacts"
	"github.com/chaindead/telegram-mcp/internal/modules/media"
	"github.com/chaindead/telegram-mcp/internal/modules/messaging"
	"github.com/chaindead/telegram-mcp/internal/modules/realtime"
)

// Account is one Telegram account: the shared kernel and every module.
type Account struct {
	Label  string
	Kernel *kernel.Client

	Account   *account.Module
	Admin     *admin.Module
	Audit     *audit.Module
	Bots      *bots.Module
	Chats     *chats.Module
	Contacts  *contacts.Module
	Media     *media.Module
	Messaging *messaging.Module
	Realtime  *realtime.Module
}

// NewAccount builds the modules of one account on top of its kernel and
// wires them to the kernel's event bus.
func NewAccount(c *kernel.Client) (*Account, error) {
	aud, err := audit.New(c.DB(), c.AccountLabel, c.Bus)
	if err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}
	con, err := contacts.New(c)
	if err != nil {
		return nil, fmt.Errorf("contacts: %w", err)
	}
	return &Account{
		Label:     c.AccountLabel,
		Kernel:    c,
		Account:   account.New(c),
		Admin:     admin.New(c),
		Audit:     aud,
		Bots:      bots.New(c),
		Chats:     chats.New(c),
		Contacts:  con,
		Media:     media.New(c),
		Messaging: messaging.New(c),
		Realtime:  realtime.New(c),
	}, nil
}

// Open opens the default account of a session path (JSON file or SQLite).
func Open(appID int, appHash, sessionPath string) (*Account, error) {
	return NewAccount(kernel.New(appID, appHash, sessionPath))
}

// OpenAccount opens one account of a shared session database.
func OpenAccount(appID int, appHash string, db *sql.DB, label string) (*Account, error) {
	return NewAccount(kernel.NewAccount(appID, appHash, db, label))
}

// Close stops the account's Telegram connection.
func (a *Account) Close() { a.Kernel.Close() }
