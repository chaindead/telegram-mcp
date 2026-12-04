// Package audit is the audit module: it records every write and destructive
// tool call of an account, with the target chat and a hash of the arguments.
//
// It owns no tools. It listens for contracts.ToolInvoked on the event bus.
package audit

import (
	"context"
	"database/sql"

	"github.com/chaindead/telegram-mcp/internal/contracts"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
)

// Module is the audit module of one account.
type Module struct {
	log *AuditLog
}

// New opens the account's audit log and subscribes it to tool calls.
func New(db *sql.DB, account string, bus *eventbus.Bus) (*Module, error) {
	l, err := newAuditLog(db, account)
	if err != nil {
		return nil, err
	}
	eventbus.Subscribe(bus, func(_ context.Context, e contracts.ToolInvoked) {
		l.Record(e.Tool, e.Tier, e.Args, e.Err)
	})
	return &Module{log: l}, nil
}

// Log is the account's audit log.
func (m *Module) Log() *AuditLog { return m.log }
